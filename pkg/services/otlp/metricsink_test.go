package otlp

import (
	"bytes"
	"context"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/VictoriaMetrics/VictoriaMetrics/lib/protoparser/opentelemetry/stream"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage"
	"github.com/otelfleet/otelfleet/pkg/storage/tsdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var testDB tsdb.DB

func TestMain(m *testing.M) {
	flag.Parse()
	dir, err := os.MkdirTemp("", "otlp-tsdb-test")
	if err != nil {
		panic(err)
	}
	testDB, err = tsdb.Open(tsdb.Options{Path: dir, Retention: 24 * time.Hour})
	if err != nil {
		panic(err)
	}
	stream.InitDecodeOptions()
	code := m.Run()
	_ = testDB.Close()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type sample struct {
	timestamp int64
	value     float64
}

func strAttr(key, value string) *commonpb.KeyValue {
	return &commonpb.KeyValue{Key: key, Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: value}}}
}

func exportRequest(source string, ts time.Time) *colmetricspb.ExportMetricsServiceRequest {
	nanos := uint64(ts.UnixNano())
	attrs := []*commonpb.KeyValue{strAttr("host", "a")}
	return &colmetricspb.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			Resource: &resourcepb.Resource{Attributes: []*commonpb.KeyValue{strAttr("source", source)}},
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Scope: &commonpb.InstrumentationScope{Name: "test", Version: "v1", Attributes: []*commonpb.KeyValue{strAttr("scope_attr", "s")}},
				Metrics: []*metricspb.Metric{
					{
						Name: "test_gauge",
						Data: &metricspb.Metric_Gauge{Gauge: &metricspb.Gauge{DataPoints: []*metricspb.NumberDataPoint{{
							TimeUnixNano: nanos,
							Attributes:   attrs,
							Value:        &metricspb.NumberDataPoint_AsDouble{AsDouble: 1.5},
						}}}},
					},
					{
						Name: "test_sum",
						Data: &metricspb.Metric_Sum{Sum: &metricspb.Sum{
							IsMonotonic:            true,
							AggregationTemporality: metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
							DataPoints: []*metricspb.NumberDataPoint{{
								TimeUnixNano: nanos,
								Attributes:   attrs,
								Value:        &metricspb.NumberDataPoint_AsInt{AsInt: 10},
							}},
						}},
					},
					{
						Name: "test_hist",
						Data: &metricspb.Metric_Histogram{Histogram: &metricspb.Histogram{
							AggregationTemporality: metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
							DataPoints: []*metricspb.HistogramDataPoint{{
								TimeUnixNano:   nanos,
								Attributes:     attrs,
								Count:          3,
								Sum:            proto.Float64(4.5),
								BucketCounts:   []uint64{1, 2},
								ExplicitBounds: []float64{1},
							}},
						}},
					},
				},
			}},
		}},
	}
}

func sendHTTPProto(t *testing.T, s *MetricsServer, body []byte) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/metrics", bytes.NewReader(body))
	req.Header.Set("Content-Type", contentTypePb)
	rr := httptest.NewRecorder()
	s.handleMetricsPost(rr, req)
	return rr.Code
}

func sourceSearchQuery(source string, ts time.Time) *storage.SearchQuery {
	return storage.NewSearchQuery(
		ts.Add(-time.Hour).UnixMilli(),
		ts.Add(time.Hour).UnixMilli(),
		[][]storage.TagFilter{{{Key: []byte("source"), Value: []byte(source)}}},
		0,
	)
}

func storedNames(t *testing.T, sq *storage.SearchQuery) []string {
	t.Helper()
	raw, err := testDB.SearchMetricNames(context.Background(), nil, sq)
	require.NoError(t, err)
	names := make([]string, 0, len(raw))
	for _, r := range raw {
		var mn storage.MetricName
		require.NoError(t, mn.UnmarshalString(r))
		names = append(names, mn.String())
	}
	return names
}

func storedSamples(t *testing.T, sq *storage.SearchQuery) map[string][]sample {
	t.Helper()
	sr, _, err := testDB.GetSearch(context.Background(), nil, sq)
	require.NoError(t, err)
	defer testDB.PutSearch(sr)

	got := map[string][]sample{}
	tr := sq.GetTimeRange()
	for sr.NextMetricBlock(context.Background()) {
		var mn storage.MetricName
		require.NoError(t, mn.Unmarshal(sr.MetricBlockRef.MetricName))
		var block storage.Block
		sr.MetricBlockRef.BlockRef.MustReadBlock(&block)
		require.NoError(t, block.UnmarshalData())
		timestamps, values := block.AppendRowsWithTimeRangeFilter(nil, nil, tr)
		for i := range timestamps {
			got[mn.String()] = append(got[mn.String()], sample{timestamp: timestamps[i], value: values[i]})
		}
	}
	require.NoError(t, sr.Error())
	return got
}

func expectedSeries(source string, ts time.Time) map[string][]sample {
	scope := `scope.attributes.scope_attr="s",scope.name="test",scope.version="v1",source="` + source + `"`
	at := func(v float64) []sample { return []sample{{timestamp: ts.UnixMilli(), value: v}} }
	return map[string][]sample{
		`test_gauge{host="a",` + scope + `}`:                 at(1.5),
		`test_sum{host="a",` + scope + `}`:                   at(10),
		`test_hist_bucket{host="a",le="1",` + scope + `}`:    at(1),
		`test_hist_bucket{host="a",le="+Inf",` + scope + `}`: at(3),
		`test_hist_sum{host="a",` + scope + `}`:              at(4.5),
		`test_hist_count{host="a",` + scope + `}`:            at(3),
	}
}

func TestMetricSinkIngest(t *testing.T) {
	s := newMetricsServer(testDB)
	ts := time.Now().Truncate(time.Millisecond)

	for _, tc := range []struct {
		name string
		send func(t *testing.T, req *colmetricspb.ExportMetricsServiceRequest)
	}{
		{
			name: "http-protobuf",
			send: func(t *testing.T, req *colmetricspb.ExportMetricsServiceRequest) {
				body, err := proto.Marshal(req)
				require.NoError(t, err)
				assert.Equal(t, http.StatusOK, sendHTTPProto(t, s, body))
			},
		},
		{
			name: "grpc-export",
			send: func(t *testing.T, req *colmetricspb.ExportMetricsServiceRequest) {
				_, err := s.Export(context.Background(), req)
				require.NoError(t, err)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.send(t, exportRequest(tc.name, ts))
			testDB.DebugFlush()

			want := expectedSeries(tc.name, ts)
			sq := sourceSearchQuery(tc.name, ts)
			assert.ElementsMatch(t, keys(want), storedNames(t, sq))
			assert.Equal(t, want, storedSamples(t, sq))
		})
	}

	t.Run("malformed body", func(t *testing.T) {
		sq := storage.NewSearchQuery(
			ts.Add(-time.Hour).UnixMilli(),
			ts.Add(time.Hour).UnixMilli(),
			[][]storage.TagFilter{{{Key: []byte("__name__"), Value: []byte(".+"), IsRegexp: true}}},
			0,
		)
		before := storedNames(t, sq)

		assert.Equal(t, http.StatusBadRequest, sendHTTPProto(t, s, []byte("not a protobuf")))
		err := s.ingest(context.Background(), []byte("not a protobuf"), "")
		assert.Equal(t, codes.InvalidArgument, status.Code(err))

		testDB.DebugFlush()
		assert.ElementsMatch(t, before, storedNames(t, sq))
	})
}

func keys(m map[string][]sample) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
