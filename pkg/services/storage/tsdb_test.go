package storage

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/VictoriaMetrics/VictoriaMetrics/lib/prompb"
	vmstorage "github.com/VictoriaMetrics/VictoriaMetrics/lib/storage"
	"github.com/gorilla/mux"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	"github.com/otelfleet/otelfleet/pkg/config"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

type noopTracers struct{}

func (noopTracers) Provider(serviceutil.Module) trace.TracerProvider {
	return noop.NewTracerProvider()
}

type promResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

type promListResponse struct {
	Status string `json:"status"`
	Data   []any  `json:"data"`
}

func newTSDBStorageService(t *testing.T) (*StorageService, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	s, err := NewStorageService(slog.Default(), &config.StorageConfig{
		File: &config.StorageConfigFilesystem{Path: filepath.Join(dir, "kv")},
		TSDB: &config.StorageConfigTSDB{Path: filepath.Join(dir, "tsdb"), Retention: 24 * time.Hour},
	}, noop.NewTracerProvider())
	require.NoError(t, err)

	router := mux.NewRouter()
	inst := otelfleet_svc.NewHTTPInstrumentation(router, slog.Default(), noopTracers{})
	inst.Authenticator = authenticator.NewNoop()
	s.ConfigureHTTP(inst.ForService(serviceutil.Storage))

	srv := httptest.NewServer(router)
	t.Cleanup(func() {
		srv.Close()
		assert.NoError(t, s.stopping(nil))
	})
	return s, srv
}

func writeSamples(t *testing.T, s *StorageService, ts time.Time) {
	t.Helper()
	row := func(value float64, labels ...prompb.Label) vmstorage.MetricRow {
		return vmstorage.MetricRow{
			MetricNameRaw: vmstorage.MarshalMetricNameRaw(nil, labels),
			Timestamp:     ts.UnixMilli(),
			Value:         value,
		}
	}
	require.NoError(t, s.Appender().WriteRows([]vmstorage.MetricRow{
		row(1.5, prompb.Label{Name: "__name__", Value: "cpu_usage"}, prompb.Label{Name: "host", Value: "a"}),
		row(2.5, prompb.Label{Name: "__name__", Value: "cpu_usage"}, prompb.Label{Name: "host", Value: "b"}),
	}))
	s.tsdb.DebugFlush()
}

func getJSON(t *testing.T, srv *httptest.Server, path string, query url.Values, wantStatus int, out any) {
	t.Helper()
	resp, err := http.Get(srv.URL + path + "?" + query.Encode())
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, wantStatus, resp.StatusCode)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(out))
}

func TestPrometheusAPI(t *testing.T) {
	s, srv := newTSDBStorageService(t)
	now := time.Now()
	writeSamples(t, s, now.Add(-time.Minute))
	queryTime := url.Values{"time": {now.Format(time.RFC3339)}}

	t.Run("instant query", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			query string
			want  map[string]string
		}{
			{name: "selector", query: `cpu_usage{host="a"}`, want: map[string]string{"a": "1.5"}},
			{name: "all series", query: `cpu_usage`, want: map[string]string{"a": "1.5", "b": "2.5"}},
			{name: "aggregation", query: `sum(cpu_usage)`, want: map[string]string{"": "4"}},
			{name: "no match", query: `missing_metric`, want: map[string]string{}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				q := url.Values{"query": {tc.query}, "time": queryTime["time"]}
				var resp promResponse
				getJSON(t, srv, "/prometheus/api/v1/query", q, http.StatusOK, &resp)
				assert.Equal(t, "success", resp.Status)
				assert.Equal(t, "vector", resp.Data.ResultType)
				got := map[string]string{}
				for _, r := range resp.Data.Result {
					require.Len(t, r.Value, 2)
					got[r.Metric["host"]] = r.Value[1].(string)
				}
				assert.Equal(t, tc.want, got)
			})
		}
	})

	t.Run("label values", func(t *testing.T) {
		var resp promListResponse
		getJSON(t, srv, "/prometheus/api/v1/label/host/values", url.Values{}, http.StatusOK, &resp)
		assert.Equal(t, "success", resp.Status)
		assert.ElementsMatch(t, []any{"a", "b"}, resp.Data)
	})

	t.Run("perses support routes", func(t *testing.T) {
		for _, tc := range []struct {
			path        string
			wantSuccess bool
		}{
			{path: "/prometheus/-/healthy"},
			{path: "/prometheus/api/v1/status/buildinfo", wantSuccess: true},
		} {
			t.Run(tc.path, func(t *testing.T) {
				resp, err := http.Get(srv.URL + tc.path)
				require.NoError(t, err)
				defer resp.Body.Close()
				require.Equal(t, http.StatusOK, resp.StatusCode)
				if !tc.wantSuccess {
					return
				}
				var body buildInfoBody
				require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
				assert.Equal(t, "success", body.Status)
			})
		}
	})

	t.Run("invalid query", func(t *testing.T) {
		var resp promErrorBody
		getJSON(t, srv, "/prometheus/api/v1/query", url.Values{"query": {"sum("}}, http.StatusUnprocessableEntity, &resp)
		assert.Equal(t, "error", resp.Status)
		assert.NotEmpty(t, resp.Error)
	})
}
