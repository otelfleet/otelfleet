package plugin

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/gorilla/mux"
	"github.com/grafana/dskit/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/plugin"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/services/otlp"
	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
)

type noopTracers struct{}

func (noopTracers) Provider(serviceutil.Module) trace.TracerProvider {
	return noop.NewTracerProvider()
}

type pluginRequest struct {
	method    string
	path      string
	rawQuery  string
	form      url.Values
	accountID string
	projectID string
	encoding  string
}

type fakePlugin struct {
	socket  string
	server  *http.Server
	exitedC chan struct{}

	mu       sync.Mutex
	requests []pluginRequest
	status   int
}

func newFakePlugin(t *testing.T) *fakePlugin {
	t.Helper()
	dir, err := os.MkdirTemp("", "fake-plugin-") //nolint:usetesting // unix socket paths are length limited
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	f := &fakePlugin{socket: filepath.Join(dir, "http.sock"), exitedC: make(chan struct{}), status: http.StatusNoContent}
	ln, err := net.Listen("unix", f.socket)
	require.NoError(t, err)
	f.server = &http.Server{Handler: http.HandlerFunc(f.handle)}
	go func() { _ = f.server.Serve(ln) }()
	t.Cleanup(func() { _ = f.server.Close() })
	return f
}

func (f *fakePlugin) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = r.ParseForm()
	f.requests = append(f.requests, pluginRequest{
		method:    r.Method,
		path:      r.URL.Path,
		rawQuery:  r.URL.RawQuery,
		form:      r.Form,
		accountID: r.Header.Get("AccountID"),
		projectID: r.Header.Get("ProjectID"),
		encoding:  r.Header.Get("Content-Encoding"),
	})
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	w.WriteHeader(f.status)
}

func (f *fakePlugin) setStatus(code int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = code
}

func (f *fakePlugin) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakePlugin) lastRequest() pluginRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[len(f.requests)-1]
}

func (f *fakePlugin) Transport() http.RoundTripper {
	return &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", f.socket)
	}}
}

func (f *fakePlugin) Exited() <-chan struct{}         { return f.exitedC }
func (f *fakePlugin) Ping() error                     { return nil }
func (f *fakePlugin) Close(ctx context.Context) error { return f.server.Shutdown(ctx) }

func newService(t *testing.T, kind plugin.Kind, cfg *config.StorageConfigPlugin) *Service {
	t.Helper()
	s, err := New(Options{
		Kind:           kind,
		Config:         cfg,
		Logger:         slog.Default(),
		TracerProvider: noop.NewTracerProvider(),
	})
	require.NoError(t, err)
	return s
}

func startService(t *testing.T, kind plugin.Kind, fake *fakePlugin) (*Service, *httptest.Server) {
	t.Helper()
	s := newService(t, kind, &config.StorageConfigPlugin{})
	s.open = func(context.Context, plugin.Options) (process, error) { return fake, nil }
	srv := serveHTTP(t, s)
	require.NoError(t, services.StartAndAwaitRunning(context.Background(), s))
	t.Cleanup(func() { _ = services.StopAndAwaitTerminated(context.Background(), s) })
	return s, srv
}

func serveHTTP(t *testing.T, s *Service) *httptest.Server {
	t.Helper()
	router := mux.NewRouter()
	inst := otelfleet_svc.NewHTTPInstrumentation(router, slog.Default(), noopTracers{})
	inst.Authenticate = func(context.Context, *http.Request) error { return nil }
	s.ConfigureHTTP(inst.ForService(serviceutil.Module("metrics-plugin")))
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, srv *httptest.Server, path string, header http.Header) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	require.NoError(t, err)
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := srv.Client().Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestServiceProxy(t *testing.T) {
	t.Parallel()
	fake := newFakePlugin(t)
	_, srv := startService(t, plugin.KindMetrics, fake)

	t.Run("allowlisted routes proxied", func(t *testing.T) {
		for _, path := range []string{
			"/prometheus/api/v1/query",
			"/prometheus/api/v1/query_range",
			"/prometheus/api/v1/series",
			"/prometheus/api/v1/labels",
			"/prometheus/api/v1/label/job/values",
			"/prometheus/api/v1/metadata",
			"/prometheus/api/v1/status/tsdb",
			"/prometheus/api/v1/export",
		} {
			resp := get(t, srv, path, nil)
			assert.Equal(t, http.StatusNoContent, resp.StatusCode, path)
			assert.Equal(t, path, fake.lastRequest().path)
		}
	})

	t.Run("other routes not found", func(t *testing.T) {
		for _, path := range []string{
			"/prometheus/api/v1/admin/tsdb/delete_series",
			"/prometheus/api/v1/import",
			"/vmui",
			"/metrics",
			"/flags",
			"/snapshot/create",
			"/opentelemetry/v1/metrics",
		} {
			assert.Equal(t, http.StatusNotFound, get(t, srv, path, nil).StatusCode, path)
		}
	})

	// FIXME: we don't handle ProjectID or AccountID yet.
	t.Run("tenant headers stripped", func(t *testing.T) {
		get(t, srv, "/prometheus/api/v1/labels", http.Header{"Accountid": {"7"}, "Projectid": {"8"}})
		req := fake.lastRequest()
		assert.Empty(t, req.accountID)
		assert.Empty(t, req.projectID)
	})

	t.Run("embedded cors headers stripped", func(t *testing.T) {
		resp := get(t, srv, "/prometheus/api/v1/labels", nil)
		require.Equal(t, http.StatusNoContent, resp.StatusCode)
		assert.Empty(t, resp.Header.Values("Access-Control-Allow-Origin"))
		assert.Empty(t, resp.Header.Values("Access-Control-Allow-Headers"))
	})

	t.Run("buildinfo served locally", func(t *testing.T) {
		resp := get(t, srv, "/prometheus/api/v1/status/buildinfo", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), `"2.53.0"`)
	})

	t.Run("healthy", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, get(t, srv, "/prometheus/-/healthy", nil).StatusCode)
	})

	t.Run("dial error is unavailable", func(t *testing.T) {
		require.NoError(t, fake.server.Close())
		assert.Equal(t, http.StatusServiceUnavailable, get(t, srv, "/prometheus/api/v1/query", nil).StatusCode)
	})
}

func TestServiceStopped(t *testing.T) {
	t.Parallel()
	fake := newFakePlugin(t)
	s, srv := startService(t, plugin.KindMetrics, fake)
	require.NoError(t, services.StopAndAwaitTerminated(context.Background(), s))

	assert.Equal(t, http.StatusServiceUnavailable, get(t, srv, "/prometheus/-/healthy", nil).StatusCode)
	assert.Equal(t, http.StatusServiceUnavailable, get(t, srv, "/prometheus/api/v1/query", nil).StatusCode)
	assert.ErrorIs(t, s.Ingest(context.Background(), []byte("x"), ""), otlp.ErrUnavailable)
}

func TestServicePluginExit(t *testing.T) {
	t.Parallel()
	fake := newFakePlugin(t)
	s, _ := startService(t, plugin.KindMetrics, fake)
	close(fake.exitedC)
	assert.Error(t, s.AwaitTerminated(context.Background()))
	assert.Equal(t, services.Failed, s.State())
}

func TestServiceDisabled(t *testing.T) {
	t.Parallel()
	for kind, paths := range map[plugin.Kind][]string{
		plugin.KindMetrics: {"/prometheus/-/healthy", "/prometheus/api/v1/query", "/prometheus/api/v1/status/buildinfo"},
		plugin.KindLogs:    {"/victorialogs/-/healthy", "/victorialogs/select/logsql/query", "/victorialogs/select/logsql/field_names"},
		plugin.KindTraces:  {"/victoriatraces/-/healthy", "/victoriatraces/select/tempo/api/search", "/victoriatraces/select/tempo/api/v2/search/tags"},
	} {
		t.Run(string(kind), func(t *testing.T) {
			s := newService(t, kind, nil)
			srv := serveHTTP(t, s)
			require.NoError(t, services.StartAndAwaitRunning(context.Background(), s))
			t.Cleanup(func() { _ = services.StopAndAwaitTerminated(context.Background(), s) })

			assert.Nil(t, s.Ingester())
			for _, path := range paths {
				assert.Equal(t, http.StatusNotFound, get(t, srv, path, nil).StatusCode, path)
			}
		})
	}
}

func postForm(t *testing.T, srv *httptest.Server, path string, form url.Values) *http.Response {
	t.Helper()
	resp, err := srv.Client().PostForm(srv.URL+path, form)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestServicePrefixedProxy(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		kind       plugin.Kind
		prefix     string
		proxied    []string
		notFound   []string
		ingestPath string
	}{
		{
			kind:   plugin.KindLogs,
			prefix: "/victorialogs",
			proxied: []string{
				"/select/logsql/stats_query_range",
				"/select/logsql/field_names",
				"/select/logsql/field_values",
				"/select/logsql/query",
			},
			notFound: []string{
				"/victorialogs/select/logsql/tail",
				"/victorialogs/select/logsql/hits",
				"/victorialogs/select/vmui",
				"/victorialogs/insert/opentelemetry/v1/logs",
				"/victorialogs/internal/force_flush",
				"/select/logsql/query",
			},
			ingestPath: "/insert/opentelemetry/v1/logs",
		},
		{
			kind:   plugin.KindTraces,
			prefix: "/victoriatraces",
			proxied: []string{
				"/select/tempo/api/search?q=%7B%7D&limit=21",
				"/select/tempo/api/v2/traces/4bf92f3577b34da6a3ce929d0e0e4736",
				"/select/tempo/api/v2/search/tags?scope=span",
				"/select/tempo/api/v2/search/tag/resource.service.name/values",
			},
			notFound: []string{
				"/victoriatraces/select/jaeger/api/services",
				"/victoriatraces/select/tempo/api/traces/4bf92f3577b34da6a3ce929d0e0e4736",
				"/victoriatraces/select/tempo/api/metrics/query_range",
				"/victoriatraces/select/tempo/api/echo",
				"/victoriatraces/select/logsql/query",
				"/victoriatraces/select/vmui",
				"/victoriatraces/insert/opentelemetry/v1/traces",
				"/victoriatraces/internal/force_flush",
				"/select/tempo/api/search",
			},
			ingestPath: "/insert/opentelemetry/v1/traces",
		},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			fake := newFakePlugin(t)
			s, srv := startService(t, tc.kind, fake)

			t.Run("prefix stripped", func(t *testing.T) {
				for _, path := range tc.proxied {
					resp := get(t, srv, tc.prefix+path, nil)
					assert.Equal(t, http.StatusNoContent, resp.StatusCode, path)
					want, err := url.Parse(path)
					require.NoError(t, err)
					req := fake.lastRequest()
					assert.Equal(t, want.Path, req.path)
					if want.RawQuery != "" {
						assert.Equal(t, want.RawQuery, req.rawQuery)
					}
				}
			})

			t.Run("other routes not found", func(t *testing.T) {
				for _, path := range tc.notFound {
					assert.Equal(t, http.StatusNotFound, get(t, srv, path, nil).StatusCode, path)
				}
			})

			// FIXME: we don't handle ProjectID or AccountID yet.
			t.Run("tenant headers stripped", func(t *testing.T) {
				get(t, srv, tc.prefix+tc.proxied[0], http.Header{"Accountid": {"7"}, "Projectid": {"8"}})
				req := fake.lastRequest()
				assert.Empty(t, req.accountID)
				assert.Empty(t, req.projectID)
			})

			t.Run("healthy", func(t *testing.T) {
				assert.Equal(t, http.StatusOK, get(t, srv, tc.prefix+"/-/healthy", nil).StatusCode)
			})

			t.Run("ingest path", func(t *testing.T) {
				require.NoError(t, s.Ingester().Ingest(context.Background(), []byte("body"), "gzip"))
				assert.Equal(t, tc.ingestPath, fake.lastRequest().path)
			})
		})
	}
}

func TestServiceLogsQueryLimit(t *testing.T) {
	t.Parallel()
	fake := newFakePlugin(t)
	_, srv := startService(t, plugin.KindLogs, fake)
	const route = "/victorialogs/select/logsql/query"

	for _, tc := range []struct {
		name      string
		limit     []string
		wantLimit string
	}{
		{name: "missing", wantLimit: "1000"},
		{name: "zero", limit: []string{"0"}, wantLimit: "1000"},
		{name: "within bounds", limit: []string{"50"}, wantLimit: "50"},
		{name: "above cap", limit: []string{"20000"}, wantLimit: "10000"},
		{name: "repeated", limit: []string{"50", "20000"}, wantLimit: "50"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := postForm(t, srv, route, url.Values{"query": {"*"}, "limit": tc.limit})
			require.Equal(t, http.StatusNoContent, resp.StatusCode)
			req := fake.lastRequest()
			assert.Equal(t, []string{tc.wantLimit}, req.form["limit"])
			assert.Equal(t, []string{"*"}, req.form["query"])
		})
	}

	for _, limit := range []string{"-1", "abc"} {
		t.Run("invalid "+limit, func(t *testing.T) {
			before := fake.requestCount()
			resp := postForm(t, srv, route, url.Values{"query": {"*"}, "limit": {limit}})
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
			assert.Equal(t, before, fake.requestCount())
		})
	}

	t.Run("get query args moved to post body", func(t *testing.T) {
		resp := get(t, srv, route+"?"+url.Values{"query": {"error"}, "limit": {"5"}}.Encode(), nil)
		require.Equal(t, http.StatusNoContent, resp.StatusCode)
		req := fake.lastRequest()
		assert.Equal(t, http.MethodPost, req.method)
		assert.Equal(t, []string{"5"}, req.form["limit"])
		assert.Equal(t, []string{"error"}, req.form["query"])
	})

	t.Run("body and query args merged", func(t *testing.T) {
		resp := postForm(t, srv, route+"?limit=20000", url.Values{"query": {"*"}, "limit": {"7"}})
		require.Equal(t, http.StatusNoContent, resp.StatusCode)
		assert.Equal(t, []string{"7"}, fake.lastRequest().form["limit"])
	})
}

func TestServiceIngest(t *testing.T) {
	t.Parallel()
	fake := newFakePlugin(t)
	s, _ := startService(t, plugin.KindMetrics, fake)

	for _, tc := range []struct {
		status  int
		wantErr error
	}{
		{status: http.StatusOK},
		{status: http.StatusNoContent},
		{status: http.StatusBadRequest, wantErr: otlp.ErrInvalid},
		{status: http.StatusRequestEntityTooLarge, wantErr: otlp.ErrInvalid},
		{status: http.StatusUnsupportedMediaType, wantErr: otlp.ErrInvalid},
		{status: http.StatusInternalServerError, wantErr: otlp.ErrUnavailable},
		{status: http.StatusServiceUnavailable, wantErr: otlp.ErrUnavailable},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			fake.setStatus(tc.status)
			err := s.Ingester().Ingest(context.Background(), []byte("body"), "gzip")
			if tc.wantErr == nil {
				require.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, tc.wantErr)
			}
			req := fake.lastRequest()
			assert.Equal(t, "/opentelemetry/v1/metrics", req.path)
			assert.Equal(t, "gzip", req.encoding)
		})
	}

	t.Run("dial error", func(t *testing.T) {
		require.NoError(t, fake.server.Close())
		err := s.Ingest(context.Background(), []byte("body"), "")
		assert.ErrorIs(t, err, otlp.ErrUnavailable)
		assert.False(t, errors.Is(err, otlp.ErrInvalid))
	})
}
