package otlp

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	collogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltracespb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/otelfleet/otelfleet/pkg/config"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
)

type noopTracers struct{}

func (noopTracers) Provider(serviceutil.Module) trace.TracerProvider {
	return noop.NewTracerProvider()
}

type recordingIngester struct {
	mu       sync.Mutex
	body     []byte
	encoding string
	err      error
}

func (r *recordingIngester) Ingest(_ context.Context, body []byte, encoding string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.body, r.encoding = body, encoding
	return r.err
}

func (r *recordingIngester) receivedInto(req proto.Message) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.encoding, proto.Unmarshal(r.body, req)
}

type signalCase struct {
	name       string
	path       string
	request    proto.Message
	newRequest func() proto.Message
	sinks      func(Ingester) Sinks
	export     func(context.Context, grpc.ClientConnInterface, proto.Message) error
}

var signalCases = []signalCase{
	{
		name:       "metrics",
		path:       "/otlp/v1/metrics",
		request:    metricsRequest(),
		newRequest: func() proto.Message { return &colmetricspb.ExportMetricsServiceRequest{} },
		sinks:      func(i Ingester) Sinks { return Sinks{Metrics: i} },
		export: func(ctx context.Context, cc grpc.ClientConnInterface, req proto.Message) error {
			_, err := colmetricspb.NewMetricsServiceClient(cc).Export(ctx, req.(*colmetricspb.ExportMetricsServiceRequest))
			return err
		},
	},
	{
		name:       "logs",
		path:       "/otlp/v1/logs",
		request:    logsRequest(),
		newRequest: func() proto.Message { return &collogspb.ExportLogsServiceRequest{} },
		sinks:      func(i Ingester) Sinks { return Sinks{Logs: i} },
		export: func(ctx context.Context, cc grpc.ClientConnInterface, req proto.Message) error {
			_, err := collogspb.NewLogsServiceClient(cc).Export(ctx, req.(*collogspb.ExportLogsServiceRequest))
			return err
		},
	},
	{
		name:       "traces",
		path:       "/otlp/v1/traces",
		request:    tracesRequest(),
		newRequest: func() proto.Message { return &coltracespb.ExportTraceServiceRequest{} },
		sinks:      func(i Ingester) Sinks { return Sinks{Traces: i} },
		export: func(ctx context.Context, cc grpc.ClientConnInterface, req proto.Message) error {
			_, err := coltracespb.NewTraceServiceClient(cc).Export(ctx, req.(*coltracespb.ExportTraceServiceRequest))
			return err
		},
	},
}

func metricsRequest() *colmetricspb.ExportMetricsServiceRequest {
	return &colmetricspb.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Metrics: []*metricspb.Metric{{
					Name: "test_gauge",
					Data: &metricspb.Metric_Gauge{Gauge: &metricspb.Gauge{DataPoints: []*metricspb.NumberDataPoint{{
						TimeUnixNano: 1,
						Value:        &metricspb.NumberDataPoint_AsDouble{AsDouble: 1.5},
					}}}},
				}},
			}},
		}},
	}
}

func logsRequest() *collogspb.ExportLogsServiceRequest {
	return &collogspb.ExportLogsServiceRequest{
		ResourceLogs: []*logspb.ResourceLogs{{
			ScopeLogs: []*logspb.ScopeLogs{{
				LogRecords: []*logspb.LogRecord{{
					TimeUnixNano: 1,
					Body:         &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "test log"}},
				}},
			}},
		}},
	}
}

func tracesRequest() *coltracespb.ExportTraceServiceRequest {
	return &coltracespb.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{{
			ScopeSpans: []*tracepb.ScopeSpans{{
				Spans: []*tracepb.Span{{
					TraceId:           bytes.Repeat([]byte{1}, 16),
					SpanId:            bytes.Repeat([]byte{2}, 8),
					Name:              "test span",
					StartTimeUnixNano: 1,
					EndTimeUnixNano:   2,
				}},
			}},
		}},
	}
}

func newTestServer(t *testing.T, sinks Sinks) *Server {
	t.Helper()
	cfg := &config.OTLPConfig{}
	cfg.Sanitize("localhost:0")
	return NewServer(cfg, sinks)
}

func newHTTPServer(t *testing.T, s *Server) *httptest.Server {
	t.Helper()
	router := mux.NewRouter()
	inst := otelfleet_svc.NewHTTPInstrumentation(router, slog.Default(), noopTracers{})
	inst.Authenticate = func(context.Context, *http.Request) error { return nil }
	s.ConfigureHTTP(inst.ForService(serviceutil.OTLP))
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv
}

func newGRPCConn(t *testing.T, s *Server) grpc.ClientConnInterface {
	t.Helper()
	ln := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	colmetricspb.RegisterMetricsServiceServer(srv, s.metricsServer)
	collogspb.RegisterLogsServiceServer(srv, s.logsServer)
	coltracespb.RegisterTraceServiceServer(srv, s.tracesServer)
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufconn",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return ln.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, err := zw.Write(data)
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func post(t *testing.T, srv *httptest.Server, path, contentType, encoding string, body []byte) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", contentType)
	if encoding != "" {
		req.Header.Set("Content-Encoding", encoding)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestSignalHTTP(t *testing.T) {
	t.Parallel()
	for _, sc := range signalCases {
		t.Run(sc.name, func(t *testing.T) {
			pb, err := proto.Marshal(sc.request)
			require.NoError(t, err)
			js, err := protojson.Marshal(sc.request)
			require.NoError(t, err)

			for _, tc := range []struct {
				name         string
				contentType  string
				encoding     string
				body         []byte
				wantStatus   int
				wantEncoding string
				wantBody     []byte
			}{
				{name: "proto", contentType: contentTypePb, body: pb, wantStatus: http.StatusOK},
				{name: "proto gzip forwarded", contentType: contentTypePb, encoding: "gzip", body: gzipBytes(t, pb), wantStatus: http.StatusOK, wantEncoding: "gzip", wantBody: gzipBytes(t, pb)},
				{name: "json", contentType: contentTypeJSON, body: js, wantStatus: http.StatusOK},
				{name: "json gzip decoded", contentType: contentTypeJSON, encoding: "gzip", body: gzipBytes(t, js), wantStatus: http.StatusOK},
				{name: "json unsupported encoding", contentType: contentTypeJSON, encoding: "zstd", body: js, wantStatus: http.StatusUnsupportedMediaType},
				{name: "proto unsupported encoding", contentType: contentTypePb, encoding: "br", body: pb, wantStatus: http.StatusUnsupportedMediaType},
				{name: "unsupported content type", contentType: "text/plain", body: pb, wantStatus: http.StatusUnsupportedMediaType},
				{name: "invalid json", contentType: contentTypeJSON, body: []byte("{"), wantStatus: http.StatusBadRequest},
			} {
				t.Run(tc.name, func(t *testing.T) {
					sink := &recordingIngester{}
					srv := newHTTPServer(t, newTestServer(t, sc.sinks(sink)))
					resp := post(t, srv, sc.path, tc.contentType, tc.encoding, tc.body)
					require.Equal(t, tc.wantStatus, resp.StatusCode)
					if tc.wantStatus != http.StatusOK {
						return
					}
					assert.Equal(t, tc.contentType, resp.Header.Get("Content-Type"))
					if tc.wantBody != nil {
						assert.Equal(t, tc.wantBody, sink.body)
						assert.Equal(t, tc.wantEncoding, sink.encoding)
						return
					}
					got := sc.newRequest()
					encoding, err := sink.receivedInto(got)
					require.NoError(t, err)
					assert.Empty(t, encoding)
					assert.True(t, proto.Equal(sc.request, got))
				})
			}

			t.Run("nil sink accepts", func(t *testing.T) {
				srv := newHTTPServer(t, newTestServer(t, Sinks{}))
				resp := post(t, srv, sc.path, contentTypePb, "", pb)
				assert.Equal(t, http.StatusOK, resp.StatusCode)
			})
		})
	}
}

func TestSignalGRPC(t *testing.T) {
	t.Parallel()
	for _, sc := range signalCases {
		t.Run(sc.name, func(t *testing.T) {
			sink := &recordingIngester{}
			conn := newGRPCConn(t, newTestServer(t, sc.sinks(sink)))
			require.NoError(t, sc.export(context.Background(), conn, sc.request))
			got := sc.newRequest()
			encoding, err := sink.receivedInto(got)
			require.NoError(t, err)
			assert.Empty(t, encoding)
			assert.True(t, proto.Equal(sc.request, got))
		})
	}
}

func TestSignalIngestStatus(t *testing.T) {
	t.Parallel()
	for _, sc := range signalCases {
		pb, err := proto.Marshal(sc.request)
		require.NoError(t, err)
		for _, tc := range []struct {
			name       string
			err        error
			wantCode   codes.Code
			wantStatus int
		}{
			{name: "invalid", err: ErrInvalid, wantCode: codes.InvalidArgument, wantStatus: http.StatusBadRequest},
			{name: "unavailable", err: ErrUnavailable, wantCode: codes.Unavailable, wantStatus: http.StatusServiceUnavailable},
			{name: "unknown", err: io.ErrUnexpectedEOF, wantCode: codes.Internal, wantStatus: http.StatusInternalServerError},
		} {
			t.Run(sc.name+" "+tc.name, func(t *testing.T) {
				s := newTestServer(t, sc.sinks(&recordingIngester{err: tc.err}))
				err := sc.export(context.Background(), newGRPCConn(t, s), sc.request)
				assert.Equal(t, tc.wantCode, status.Code(err))
				resp := post(t, newHTTPServer(t, s), sc.path, contentTypePb, "", pb)
				assert.Equal(t, tc.wantStatus, resp.StatusCode)
			})
		}
	}
}

type recordingObserver struct {
	mu        sync.Mutex
	bodies    [][]byte
	encodings []string
}

func (r *recordingObserver) Observe(body []byte, encoding string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bodies = append(r.bodies, bytes.Clone(body))
	r.encodings = append(r.encodings, encoding)
}

func (r *recordingObserver) observed() ([][]byte, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.bodies, r.encodings
}

func TestMetricsObserver(t *testing.T) {
	t.Parallel()
	req := metricsRequest()
	pb, err := proto.Marshal(req)
	require.NoError(t, err)
	js, err := protojson.Marshal(req)
	require.NoError(t, err)
	const path = "/otlp/v1/metrics"

	t.Run("grpc", func(t *testing.T) {
		obs := &recordingObserver{}
		conn := newGRPCConn(t, newTestServer(t, Sinks{Metrics: &recordingIngester{}, MetricsObserver: obs}))
		_, err := colmetricspb.NewMetricsServiceClient(conn).Export(context.Background(), req)
		require.NoError(t, err)
		bodies, encodings := obs.observed()
		require.Len(t, bodies, 1)
		got := &colmetricspb.ExportMetricsServiceRequest{}
		require.NoError(t, proto.Unmarshal(bodies[0], got))
		assert.True(t, proto.Equal(req, got))
		assert.Equal(t, []string{""}, encodings)
	})

	t.Run("http proto keeps encoding", func(t *testing.T) {
		obs := &recordingObserver{}
		srv := newHTTPServer(t, newTestServer(t, Sinks{Metrics: &recordingIngester{}, MetricsObserver: obs}))
		gz := gzipBytes(t, pb)
		resp := post(t, srv, path, contentTypePb, "gzip", gz)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		bodies, encodings := obs.observed()
		assert.Equal(t, [][]byte{gz}, bodies)
		assert.Equal(t, []string{"gzip"}, encodings)
	})

	t.Run("http json re-encoded", func(t *testing.T) {
		obs := &recordingObserver{}
		srv := newHTTPServer(t, newTestServer(t, Sinks{Metrics: &recordingIngester{}, MetricsObserver: obs}))
		resp := post(t, srv, path, contentTypeJSON, "gzip", gzipBytes(t, js))
		require.Equal(t, http.StatusOK, resp.StatusCode)
		bodies, encodings := obs.observed()
		require.Len(t, bodies, 1)
		got := &colmetricspb.ExportMetricsServiceRequest{}
		require.NoError(t, proto.Unmarshal(bodies[0], got))
		assert.True(t, proto.Equal(req, got))
		assert.Equal(t, []string{""}, encodings)
	})

	t.Run("sink error skips observer", func(t *testing.T) {
		obs := &recordingObserver{}
		s := newTestServer(t, Sinks{Metrics: &recordingIngester{err: ErrUnavailable}, MetricsObserver: obs})
		resp := post(t, newHTTPServer(t, s), path, contentTypePb, "", pb)
		assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
		_, err := colmetricspb.NewMetricsServiceClient(newGRPCConn(t, s)).Export(context.Background(), req)
		assert.Equal(t, codes.Unavailable, status.Code(err))
		bodies, _ := obs.observed()
		assert.Empty(t, bodies)
	})

	t.Run("nil sink calls observer", func(t *testing.T) {
		obs := &recordingObserver{}
		srv := newHTTPServer(t, newTestServer(t, Sinks{MetricsObserver: obs}))
		resp := post(t, srv, path, contentTypePb, "", pb)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		bodies, _ := obs.observed()
		assert.Equal(t, [][]byte{pb}, bodies)
	})
}
