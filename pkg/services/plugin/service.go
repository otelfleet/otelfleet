// Package plugin runs one embedded storage plugin per Service and
// exposes it behind otelfleet auth.
//
// Single tenant: tenant headers are stripped from proxied requests. Only
// allowlisted routes reach the plugin. Requests while the plugin is not
// Running fail with ErrUnavailable / 503 and never block.
package plugin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/grafana/dskit/services"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/plugin"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"
)

const stopTimeout = time.Minute

var (
	errNotRunning   = errors.New("plugin not running")
	errPluginExited = errors.New("plugin process exited")
	pluginURL       = &url.URL{Scheme: "http", Host: "plugin"}
)

// Options with a nil Config yield a disabled Service: no routes, nil Ingester.
type Options struct {
	Kind           plugin.Kind
	Config         *config.StorageConfigPlugin
	Logger         *slog.Logger
	TracerProvider trace.TracerProvider
}

type process interface {
	Transport() http.RoundTripper
	Exited() <-chan struct{}
	Ping() error
	Close(ctx context.Context) error
}

type Service struct {
	Options
	services.Service
	spec spec
	open func(context.Context, plugin.Options) (process, error)

	httpClient *http.Client
	proxy      *httputil.ReverseProxy

	proc process
}

func openPlugin(ctx context.Context, opts plugin.Options) (process, error) {
	return plugin.Open(ctx, opts)
}

var _ otelfleet_svc.HTTPService = (*Service)(nil)

func New(opts Options) (*Service, error) {
	sp, ok := specs[opts.Kind]
	if !ok {
		return nil, fmt.Errorf("unknown plugin kind %q", opts.Kind)
	}
	s := &Service{Options: opts, spec: sp, open: openPlugin}
	if !s.Enabled() {
		s.Service = services.NewIdleService(nil, nil)
		return s, nil
	}
	transport := otelhttp.NewTransport(runningTransport{s}, otelhttp.WithTracerProvider(opts.TracerProvider))
	s.httpClient = &http.Client{Transport: transport}
	s.proxy = &httputil.ReverseProxy{
		Rewrite:        sp.rewrite,
		ModifyResponse: stripCORSHeaders,
		Transport:      transport,
		ErrorHandler:   s.writeProxyError,
	}
	s.Service = services.NewBasicService(s.starting, s.running, s.stopping)
	return s, nil
}

func (s *Service) Enabled() bool {
	return s.Config != nil
}

func (s *Service) starting(ctx context.Context) error {
	s.Logger.With(
		"kind", s.Kind,
		"path", s.Config.Path,
		"retention", s.Config.Retention,
	).Warn("embedded storage plugin is not supported in production")
	c, err := s.open(ctx, plugin.Options{
		Kind:      s.Kind,
		Plugin:    s.Config.Plugin,
		DataPath:  s.Config.Path,
		Retention: s.Config.Retention,
		Logger:    s.Logger,
	})
	if err != nil {
		return err
	}
	s.proc = c
	return nil
}

// running fails the service if the plugin process exits; there is no restart.
func (s *Service) running(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return nil
	case <-s.proc.Exited():
		return errPluginExited
	}
}

func (s *Service) stopping(_ error) error {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	return s.proc.Close(ctx)
}

// runningPlugin is the only safe read of s.proc outside the service goroutine.
func (s *Service) runningPlugin() (process, error) {
	if s.State() != services.Running {
		return nil, errNotRunning
	}
	return s.proc, nil
}

func (s *Service) ConfigureHTTP(reg otelfleet_svc.HTTPRegistrar) {
	if !s.Enabled() {
		return
	}
	reg = reg.WithAuth(otelfleet_svc.AuthPolicy{})
	for _, route := range s.spec.proxied {
		reg.Handle(route, s.proxy)
	}
	for route, filter := range s.spec.filtered {
		reg.HandleFunc(route, s.filteredProxy(filter))
	}
	for route, h := range s.spec.local {
		reg.HandleFunc(route, h)
	}
	reg.HandleFunc(s.spec.healthyPath, s.healthyHandler)
}

func (s *Service) healthyHandler(w http.ResponseWriter, _ *http.Request) {
	if !s.isHealthy() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Service) isHealthy() bool {
	p, err := s.runningPlugin()
	return err == nil && p.Ping() == nil
}

func (s *Service) filteredProxy(filter requestFilter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := filter(r); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.proxy.ServeHTTP(w, r)
	}
}

func (s *Service) writeProxyError(w http.ResponseWriter, r *http.Request, err error) {
	s.Logger.With("err", err, "path", r.URL.Path).Debug("plugin proxy request failed")
	w.WriteHeader(http.StatusServiceUnavailable)
}

// stripCORSHeaders leaves CORS to otelfleet; vmselect, vlselect and vtselect set Access-Control-Allow-* to "*".
func stripCORSHeaders(resp *http.Response) error {
	for _, h := range []string{
		"Access-Control-Allow-Origin",
		"Access-Control-Allow-Methods",
		"Access-Control-Allow-Headers",
		"Access-Control-Allow-Credentials",
		"Access-Control-Expose-Headers",
		"Access-Control-Max-Age",
	} {
		resp.Header.Del(h)
	}
	return nil
}

type runningTransport struct {
	s *Service
}

func (t runningTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	p, err := t.s.runningPlugin()
	if err != nil {
		return nil, err
	}
	return p.Transport().RoundTrip(req)
}
