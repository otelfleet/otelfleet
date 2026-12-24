package plugin

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	collogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltracespb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

var plugins = map[Kind]string{}

func TestMain(m *testing.M) {
	os.Exit(runWithPlugins(m))
}

func runWithPlugins(m *testing.M) int {
	dir, err := os.MkdirTemp("", "plugin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	for _, kind := range []Kind{KindMetrics, KindLogs, KindTraces} {
		path := filepath.Join(dir, "plugin_"+string(kind))
		build := exec.Command("go", "build", "-o", path, ".")
		build.Dir = filepath.Join("..", "..", "cmd", "plugin", string(kind))
		build.Stdout, build.Stderr = os.Stdout, os.Stderr
		if err := build.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "build %s plugin: %s\n", kind, err)
			return 1
		}
		plugins[kind] = path
	}
	return m.Run()
}

func openPlugin(t *testing.T, kind Kind) *Client {
	t.Helper()
	c, err := Open(context.Background(), Options{
		Kind:      kind,
		Plugin:    plugins[kind],
		DataPath:  t.TempDir(),
		Retention: 24 * time.Hour,
		Logger:    slog.Default(),
	})
	require.NoError(t, err)
	return c
}

func exportBody(t *testing.T, name string) []byte {
	t.Helper()
	body, err := proto.Marshal(&colmetricspb.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Metrics: []*metricspb.Metric{{
					Name: name,
					Data: &metricspb.Metric_Gauge{Gauge: &metricspb.Gauge{DataPoints: []*metricspb.NumberDataPoint{{
						TimeUnixNano: uint64(time.Now().UnixNano()),
						Value:        &metricspb.NumberDataPoint_AsDouble{AsDouble: 1.5},
					}}}},
				}},
			}},
		}},
	})
	require.NoError(t, err)
	return body
}

func do(t *testing.T, c *Client, method, path string, body io.Reader) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, "http://plugin"+path, body)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-protobuf")
	resp, err := c.Transport().RoundTrip(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(data)
}

func TestClientMetrics(t *testing.T) {
	t.Run("ingest then query", func(t *testing.T) {
		c := openPlugin(t, KindMetrics)
		t.Cleanup(func() { assert.NoError(t, c.Close(context.Background())) })
		require.NoError(t, c.Ping())

		code, msg := do(t, c, http.MethodPost, "/opentelemetry/v1/metrics", bytes.NewReader(exportBody(t, "plugin_test_gauge")))
		require.Less(t, code, 300, msg)

		query := "/prometheus/api/v1/export?" + url.Values{"match[]": {`{__name__="plugin_test_gauge"}`}}.Encode()
		assert.Eventually(t, func() bool {
			do(t, c, http.MethodGet, "/internal/force_flush", nil)
			_, out := do(t, c, http.MethodGet, query, nil)
			return bytes.Contains([]byte(out), []byte(`"plugin_test_gauge"`))
		}, 10*time.Second, 100*time.Millisecond)
	})

	t.Run("close waits for in-flight request", func(t *testing.T) {
		c := openPlugin(t, KindMetrics)
		body := exportBody(t, "plugin_inflight_gauge")
		pr, pw := io.Pipe()
		req, err := http.NewRequest(http.MethodPost, "http://plugin/opentelemetry/v1/metrics", pr)
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-protobuf")
		req.ContentLength = int64(len(body))

		respC := make(chan *http.Response, 1)
		go func() {
			resp, err := c.Transport().RoundTrip(req)
			assert.NoError(t, err)
			respC <- resp
		}()
		_, err = pw.Write(body[:1])
		require.NoError(t, err)

		closedC := make(chan error, 1)
		go func() { closedC <- c.Close(context.Background()) }()
		select {
		case <-closedC:
			assert.Fail(t, "Close returned with a request in flight")
		case <-time.After(500 * time.Millisecond):
		}

		_, err = pw.Write(body[1:])
		require.NoError(t, err)
		require.NoError(t, pw.Close())
		resp := <-respC
		require.NotNil(t, resp)
		_ = resp.Body.Close()
		assert.Less(t, resp.StatusCode, 300)
		assert.NoError(t, <-closedC)
		assert.NoDirExists(t, c.socketDir)
	})

	t.Run("plugin kill closes exited", func(t *testing.T) {
		c := openPlugin(t, KindMetrics)
		pid := c.plugin.ReattachConfig().Pid
		require.NoError(t, syscall.Kill(pid, syscall.SIGKILL))
		select {
		case <-c.Exited():
		case <-time.After(10 * time.Second):
			assert.Fail(t, "Exited not closed after plugin kill")
		}
		assert.Error(t, c.Close(context.Background()))
		assert.NoDirExists(t, c.socketDir)
	})
}

func TestOpenFails(t *testing.T) {
	t.Run("missing binary", func(t *testing.T) {
		_, err := Open(context.Background(), Options{
			Kind:      KindMetrics,
			Plugin:    filepath.Join(t.TempDir(), "missing"),
			DataPath:  t.TempDir(),
			Retention: 24 * time.Hour,
			Logger:    slog.Default(),
		})
		assert.Error(t, err)
	})

	t.Run("handshake cookie mismatch", func(t *testing.T) {
		orig := Handshake
		t.Cleanup(func() { Handshake = orig })
		Handshake.MagicCookieValue = "mismatch"
		_, err := Open(context.Background(), Options{
			Kind:      KindMetrics,
			Plugin:    plugins[KindMetrics],
			DataPath:  t.TempDir(),
			Retention: 24 * time.Hour,
			Logger:    slog.Default(),
		})
		assert.Error(t, err)
	})
}

func logsExportBody(t *testing.T, msg string) []byte {
	t.Helper()
	body, err := proto.Marshal(&collogspb.ExportLogsServiceRequest{
		ResourceLogs: []*logspb.ResourceLogs{{
			Resource: &resourcepb.Resource{Attributes: []*commonpb.KeyValue{{
				Key:   "service.name",
				Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "plugin-test"}},
			}}},
			ScopeLogs: []*logspb.ScopeLogs{{
				LogRecords: []*logspb.LogRecord{{
					TimeUnixNano: uint64(time.Now().UnixNano()),
					Body:         &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: msg}},
				}},
			}},
		}},
	})
	require.NoError(t, err)
	return body
}

func postOTLP(t *testing.T, c *Client, path string, body []byte, encoding string) (int, string) {
	t.Helper()
	if encoding == "gzip" {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, err := zw.Write(body)
		require.NoError(t, err)
		require.NoError(t, zw.Close())
		body = buf.Bytes()
	}
	req, err := http.NewRequest(http.MethodPost, "http://plugin"+path, bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-protobuf")
	if encoding != "" {
		req.Header.Set("Content-Encoding", encoding)
	}
	resp, err := c.Transport().RoundTrip(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(data)
}

type logsQueryRow struct {
	Msg  string `json:"_msg"`
	Time string `json:"_time"`
}

func TestClientLogs(t *testing.T) {
	c := openPlugin(t, KindLogs)
	t.Cleanup(func() { assert.NoError(t, c.Close(context.Background())) })
	require.NoError(t, c.Ping())

	for name, encoding := range map[string]string{"plain": "", "gzip": "gzip"} {
		t.Run("ingest then query "+name, func(t *testing.T) {
			msg := "plugin-test-" + name + "-message"
			code, out := postOTLP(t, c, "/insert/opentelemetry/v1/logs", logsExportBody(t, msg), encoding)
			require.Less(t, code, 300, out)

			query := "/select/logsql/query?" + url.Values{"query": {`"` + msg + `"`}, "limit": {"10"}}.Encode()
			var row logsQueryRow
			assert.Eventually(t, func() bool {
				do(t, c, http.MethodGet, "/internal/force_flush", nil)
				_, out := do(t, c, http.MethodGet, query, nil)
				line, _, _ := strings.Cut(out, "\n")
				return json.Unmarshal([]byte(line), &row) == nil && row.Msg == msg
			}, 10*time.Second, 100*time.Millisecond)
			_, err := time.Parse(time.RFC3339Nano, row.Time)
			assert.NoError(t, err, row.Time)
		})
	}

	t.Run("field names include resource attribute", func(t *testing.T) {
		code, out := do(t, c, http.MethodGet, "/select/logsql/field_names?"+url.Values{"query": {"*"}}.Encode(), nil)
		require.Equal(t, http.StatusOK, code, out)
		assert.Contains(t, out, `"service.name"`)
	})
}

func tracesExportBody(t *testing.T, traceID []byte, at time.Time) []byte {
	t.Helper()
	body, err := proto.Marshal(&coltracespb.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{{
			Resource: &resourcepb.Resource{Attributes: []*commonpb.KeyValue{
				{Key: "service.name", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "plugin-test"}}},
				{Key: "plugin.test", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "true"}}},
			}},
			ScopeSpans: []*tracepb.ScopeSpans{{
				Spans: []*tracepb.Span{{
					TraceId:           traceID,
					SpanId:            bytes.Repeat([]byte{7}, 8),
					Name:              "plugin-test-span",
					StartTimeUnixNano: uint64(at.UnixNano()),
					EndTimeUnixNano:   uint64(at.Add(time.Millisecond).UnixNano()),
				}},
			}},
		}},
	})
	require.NoError(t, err)
	return body
}

// Spans are backdated past search.latencyOffset so search sees them without waiting.
func TestClientTraces(t *testing.T) {
	c := openPlugin(t, KindTraces)
	t.Cleanup(func() { assert.NoError(t, c.Close(context.Background())) })
	require.NoError(t, c.Ping())

	at := time.Now().Add(-10 * time.Minute)
	window := url.Values{
		"start": {fmt.Sprint(at.Add(-time.Minute).Unix())},
		"end":   {fmt.Sprint(at.Add(time.Minute).Unix())},
	}
	for name, tc := range map[string]struct {
		encoding string
		traceID  []byte
	}{
		"plain": {traceID: bytes.Repeat([]byte{1}, 16)},
		"gzip":  {encoding: "gzip", traceID: bytes.Repeat([]byte{2}, 16)},
	} {
		t.Run("ingest then search "+name, func(t *testing.T) {
			code, out := postOTLP(t, c, "/insert/opentelemetry/v1/traces", tracesExportBody(t, tc.traceID, at), tc.encoding)
			require.Less(t, code, 300, out)

			q := url.Values{"q": {"{}"}, "limit": {"100"}}
			for k, v := range window {
				q[k] = v
			}
			want := hex.EncodeToString(tc.traceID)
			assert.Eventually(t, func() bool {
				do(t, c, http.MethodGet, "/internal/force_flush", nil)
				_, out := do(t, c, http.MethodGet, "/select/tempo/api/search?"+q.Encode(), nil)
				return strings.Contains(out, want)
			}, 10*time.Second, 100*time.Millisecond)
		})
	}

	// FIXME: VictoriaTraces v0.13.0 builds scoped tag filters as "resource_attr::"*, so scope= always returns empty lists.
	t.Run("tags include resource attribute", func(t *testing.T) {
		code, out := do(t, c, http.MethodGet, "/select/tempo/api/v2/search/tags?"+window.Encode(), nil)
		require.Equal(t, http.StatusOK, code, out)
		assert.Contains(t, out, `"plugin.test"`)
	})
}
