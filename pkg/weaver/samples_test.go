package weaver

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"

	"github.com/otelfleet/otelfleet/pkg/testutil/otlptestutil"
)

func TestToSamples(t *testing.T) {
	t.Parallel()
	kind := []*commonpb.KeyValue{otlptestutil.StringAttribute("foo.kind", "a")}
	for _, tc := range []struct {
		name   string
		metric *metricspb.Metric
		want   string
	}{
		{
			name: "monotonic sum",
			metric: &metricspb.Metric{Name: "foo", Unit: "s", Data: &metricspb.Metric_Sum{Sum: &metricspb.Sum{
				IsMonotonic: true,
				DataPoints:  []*metricspb.NumberDataPoint{{Attributes: kind}},
			}}},
			want: `[{"metric":{"name":"foo","instrument":"counter","unit":"s","data_points":[{"value":0,"attributes":[{"name":"foo.kind","value":"a"}]}]}}]`,
		},
		{
			name: "non-monotonic sum",
			metric: &metricspb.Metric{Name: "foo", Unit: "s", Data: &metricspb.Metric_Sum{Sum: &metricspb.Sum{
				DataPoints: []*metricspb.NumberDataPoint{{Attributes: kind}},
			}}},
			want: `[{"metric":{"name":"foo","instrument":"updowncounter","unit":"s","data_points":[{"value":0,"attributes":[{"name":"foo.kind","value":"a"}]}]}}]`,
		},
		{
			name:   "gauge",
			metric: otlptestutil.Gauge("foo", "s", kind),
			want:   `[{"metric":{"name":"foo","instrument":"gauge","unit":"s","data_points":[{"value":0,"attributes":[{"name":"foo.kind","value":"a"}]}]}}]`,
		},
		{
			name: "histogram",
			metric: &metricspb.Metric{Name: "foo", Unit: "s", Data: &metricspb.Metric_Histogram{Histogram: &metricspb.Histogram{
				DataPoints: []*metricspb.HistogramDataPoint{{Attributes: kind}},
			}}},
			want: `[{"metric":{"name":"foo","instrument":"histogram","unit":"s","data_points":[{"count":0,"attributes":[{"name":"foo.kind","value":"a"}]}]}}]`,
		},
		{
			name: "exponential histogram",
			metric: &metricspb.Metric{Name: "foo", Unit: "s", Data: &metricspb.Metric_ExponentialHistogram{ExponentialHistogram: &metricspb.ExponentialHistogram{
				DataPoints: []*metricspb.ExponentialHistogramDataPoint{{Attributes: kind}},
			}}},
			want: `[{"metric":{"name":"foo","instrument":"histogram","unit":"s","data_points":[{"count":0,"attributes":[{"name":"foo.kind","value":"a"}]}]}}]`,
		},
		{
			name: "summary skipped",
			metric: &metricspb.Metric{Name: "foo", Unit: "s", Data: &metricspb.Metric_Summary{Summary: &metricspb.Summary{
				DataPoints: []*metricspb.SummaryDataPoint{{Attributes: kind}},
			}}},
			want: `[]`,
		},
		{
			name:   "data points deduplicated by attribute set",
			metric: otlptestutil.Gauge("foo", "s", []*commonpb.KeyValue{otlptestutil.StringAttribute("a", "1"), otlptestutil.StringAttribute("b", "2")}, []*commonpb.KeyValue{otlptestutil.StringAttribute("b", "2"), otlptestutil.StringAttribute("a", "1")}, []*commonpb.KeyValue{otlptestutil.StringAttribute("a", "1")}),
			want:   `[{"metric":{"name":"foo","instrument":"gauge","unit":"s","data_points":[{"value":0,"attributes":[{"name":"a","value":"1"},{"name":"b","value":"2"}]},{"value":0,"attributes":[{"name":"a","value":"1"}]}]}}]`,
		},
		{
			name: "attribute value types",
			metric: otlptestutil.Gauge("foo", "s", []*commonpb.KeyValue{
				{Key: "bool", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_BoolValue{BoolValue: true}}},
				{Key: "int", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: 3}}},
				{Key: "double", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_DoubleValue{DoubleValue: 3}}},
				{Key: "bytes", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_BytesValue{BytesValue: []byte{1, 2}}}},
				{Key: "array", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_ArrayValue{ArrayValue: &commonpb.ArrayValue{
					Values: []*commonpb.AnyValue{{Value: &commonpb.AnyValue_DoubleValue{DoubleValue: 1.5}}, {Value: &commonpb.AnyValue_DoubleValue{DoubleValue: 2}}},
				}}}},
				{Key: "kvlist", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_KvlistValue{KvlistValue: &commonpb.KeyValueList{
					Values: []*commonpb.KeyValue{otlptestutil.StringAttribute("k", "v")},
				}}}},
			}),
			want: `[{"metric":{"name":"foo","instrument":"gauge","unit":"s","data_points":[{"value":0,"attributes":[` +
				`{"name":"array","value":[1.5,2.0]},` +
				`{"name":"bool","value":true},` +
				`{"name":"bytes","value":"AQI="},` +
				`{"name":"double","value":3.0},` +
				`{"name":"int","value":3},` +
				`{"name":"kvlist","value":{"k":"v"}}` +
				`]}]}}]`,
		},
	} {
		samples, resources := toSamples(otlptestutil.MetricsRequest(otlptestutil.ResourceMetrics("bar", tc.metric)))
		got, err := json.Marshal(samples)
		require.NoError(t, err, tc.name)
		assert.Equal(t, tc.want, string(got), tc.name)
		for _, r := range resources {
			assert.Equal(t, map[string]string{"service.name": "bar"}, r, tc.name)
		}
	}
}

func TestToSamplesCapsDataPoints(t *testing.T) {
	t.Parallel()
	var sets [][]*commonpb.KeyValue
	for i := range maxDataPointsPerMetric + 8 {
		sets = append(sets, []*commonpb.KeyValue{otlptestutil.StringAttribute("i", fmt.Sprint(i))})
	}
	samples, _ := toSamples(otlptestutil.MetricsRequest(otlptestutil.ResourceMetrics("bar", otlptestutil.Gauge("foo", "s", sets...))))
	require.Len(t, samples, 1)
	assert.Len(t, samples[0].Metric.DataPoints, maxDataPointsPerMetric)
}

func TestToSamplesResources(t *testing.T) {
	t.Parallel()
	samples, resources := toSamples(otlptestutil.MetricsRequest(
		otlptestutil.ResourceMetrics("a", otlptestutil.Gauge("foo", "s"), otlptestutil.Gauge("bar", "s")),
		otlptestutil.ResourceMetrics("b", otlptestutil.Gauge("baz", "s")),
	))
	var names []string
	for _, s := range samples {
		names = append(names, s.Metric.Name)
	}
	assert.Equal(t, []string{"foo", "bar", "baz"}, names)
	assert.Equal(t, []map[string]string{
		{"service.name": "a"},
		{"service.name": "a"},
		{"service.name": "b"},
	}, resources)
}
