package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"connectrpc.com/validate"

	"connectrpc.com/connect"
	"github.com/go-kit/log"
	"github.com/go-kit/log/level"
	dslog "github.com/grafana/dskit/log"
	"github.com/grafana/dskit/modules"
	"github.com/grafana/dskit/server"
	"github.com/grafana/dskit/services"
	"github.com/grafana/dskit/signals"
	bootstrapv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/bootstrap/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/deployment"
	logutil "github.com/otelfleet/otelfleet/pkg/logutil"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/services/opamp"
	pluginsvc "github.com/otelfleet/otelfleet/pkg/services/plugin"
	storagesvc "github.com/otelfleet/otelfleet/pkg/services/storage"
	"github.com/otelfleet/otelfleet/pkg/services/validation"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/util/connectutil"
	"github.com/otelfleet/otelfleet/pkg/util/contextutil"
	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
	"github.com/prometheus/client_golang/prometheus"
)

func initLogger(out io.Writer, logFormat string, logLevel dslog.Level) *logger {
	w := logutil.NewAsyncWriter(out, // Flush after:
		256<<10, 20, // 256KiB buffer is full (keep 20 buffers).
		1<<10, // 1K writes or 100ms.
		100*time.Millisecond,
	)

	// Use UTC timestamps and skip 5 stack frames.
	l := dslog.NewGoKitWithWriter(logFormat, w)
	l = log.With(l, "ts", log.DefaultTimestampUTC, "caller", log.Caller(5))

	// Must put the level filter last for efficiency.
	l = level.NewFilter(l, logLevel.Option)

	return &logger{w: w, Logger: l}
}

type logger struct {
	w io.WriteCloser
	log.Logger
}

type OtelFleet struct {
	logger  *slog.Logger
	cfg     config.Config
	tracers otelfleet_svc.TracerProviderFactory

	mm   *modules.Manager
	deps map[serviceutil.Module][]serviceutil.Module

	store      *storagesvc.StorageService
	tokenStore object.KeyValue[*bootstrapv1alpha1.BootstrapToken]
	deployMgr  deployment.Manager

	opampServer   *opamp.Server
	metricsPlugin *pluginsvc.Service
	logsPlugin    *pluginsvc.Service
	tracesPlugin  *pluginsvc.Service
	validation    *validation.Service

	serviceMap map[string]services.Service
	server     *server.Server
	serverConf server.Config
	serverLog  *logger

	readyC    chan struct{}
	shutdownC chan struct{}

	autenticator         authenticator.Authenticator
	browserAuthenticator authenticator.Authenticator

	connectOpts         []connect.HandlerOption
	httpInstrumentation *otelfleet_svc.HTTPInstrumentation
	grpcInstrumentation *otelfleet_svc.GRPCInstrumentation
}

type PrometheusRegistry interface {
	prometheus.Registerer
	prometheus.Gatherer
}

type options struct {
	registerer prometheus.Registerer
	gatherer   prometheus.Gatherer
	logger     *slog.Logger
	logWriter  io.Writer
}

type Option func(*options)

// WithPrometheusRegistry registers server metrics in reg and serves /metrics from it.
// This allows us to run multiple otelfleet instances in process.
func WithPrometheusRegistry(reg PrometheusRegistry) Option {
	return func(o *options) {
		o.registerer = reg
		o.gatherer = reg
	}
}

func WithLogger(l *slog.Logger) Option {
	return func(o *options) {
		o.logger = l
	}
}

func WithLogWriter(w io.Writer) Option {
	return func(o *options) {
		o.logWriter = w
	}
}

func New(cfg config.Config, tracers otelfleet_svc.TracerProviderFactory, opts ...Option) (*OtelFleet, error) {
	o := options{
		registerer: prometheus.DefaultRegisterer,
		gatherer:   prometheus.DefaultGatherer,
		logger:     slog.New(slog.DiscardHandler),
		logWriter:  os.Stderr,
	}
	for _, opt := range opts {
		opt(&o)
	}
	l := o.logger
	f := &OtelFleet{
		logger:  l,
		cfg:     cfg,
		tracers: tracers,
		connectOpts: []connect.HandlerOption{
			connect.WithInterceptors(validate.NewInterceptor(), connectutil.StatusInterceptor()),
		},
		readyC:    make(chan struct{}),
		shutdownC: make(chan struct{}),
	}

	httpListenHost, httpListenPort, err := net.SplitHostPort(cfg.HttpListenAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse http_listen_addr : %w", err)
	}
	httpListenPortNum, err := strconv.Atoi(httpListenPort)
	if err != nil {
		return nil, fmt.Errorf("http_listen_addr port is not a number : %w", err)
	}

	grpcListenHost, grpcListenPort, err := net.SplitHostPort(cfg.GRPCListenAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse grpc_listen_addr : %w", err)
	}

	grpcListenPortNum, err := strconv.Atoi(grpcListenPort)
	if err != nil {
		return nil, fmt.Errorf("grpc_listen_addr port is not a number : %w", err)
	}

	conf := server.Config{
		HTTPListenNetwork:             cfg.HttpListenNetwork,
		HTTPListenAddress:             httpListenHost,
		HTTPListenPort:                httpListenPortNum,
		GRPCListenAddress:             grpcListenHost,
		GRPCListenPort:                grpcListenPortNum,
		DoNotAddDefaultHTTPMiddleware: true,
		Registerer:                    o.registerer,
		Gatherer:                      o.gatherer,
		LogFormat:                     dslog.LogfmtFormat,
		LogLevel: dslog.Level{
			Option: level.AllowInfo(),
		},
	}
	conf.GRPCMiddleware = append(conf.GRPCMiddleware,
		otelfleet_svc.GRPCUnaryInstrumentation(l.With("service", serviceutil.OTLP), tracers.Provider(serviceutil.OTLP)),
	)
	conf.GRPCStreamMiddleware = append(conf.GRPCStreamMiddleware,
		otelfleet_svc.GRPCStreamInstrumentation(l.With("service", serviceutil.OTLP), tracers.Provider(serviceutil.OTLP)),
	)
	if cfg.Certificates != nil {
		conf.HTTPTLSConfig = server.TLSConfig{
			TLSCertPath: cfg.Certificates.Server.CertFile,
			TLSKeyPath:  cfg.Certificates.Server.KeyFile,
			ClientAuth:  "VerifyClientCertIfGiven",
			ClientCAs:   cfg.Certificates.Collectors.CaCertFile,
		}
		conf.GRPCTLSConfig = server.TLSConfig{
			TLSCertPath: cfg.Certificates.Server.CertFile,
			TLSKeyPath:  cfg.Certificates.Server.KeyFile,
		}
	}

	serverLog := initLogger(o.logWriter, conf.LogFormat, conf.LogLevel)
	f.serverLog = serverLog
	conf.Log = serverLog
	f.serverConf = conf
	if err := f.setupModuleManager(); err != nil {
		_ = serverLog.w.Close()
		return nil, err
	}

	srv, err := server.New(conf)
	if err != nil {
		_ = serverLog.w.Close()
		return nil, err
	}
	f.server = srv
	f.httpInstrumentation = otelfleet_svc.NewHTTPInstrumentation(srv.HTTP, l, tracers, f.connectOpts...)
	f.grpcInstrumentation = otelfleet_svc.NewGRPCInstrumentation(srv.GRPC, tracers)
	browserAuth := authenticator.Func(func(ctx context.Context, r *http.Request) (authenticator.Connection, error) {
		if f.cfg.Oauth == nil {
			return authenticator.Connection{Method: authenticator.AuthMethodNone}, nil
		}
		if f.browserAuthenticator == nil {
			return authenticator.Connection{}, status.Error(codes.Unauthenticated, "authentication unavailable")
		}
		return f.browserAuthenticator.AuthenticateRequest(ctx, r)
	})
	f.httpInstrumentation.Authenticator = browserAuth
	f.grpcInstrumentation.Authenticator = browserAuth

	return f, nil
}

// Ready is closed once all services started by Run are healthy.
func (o *OtelFleet) Ready() <-chan struct{} {
	return o.readyC
}

type Listeners struct {
	HTTP  net.Addr
	GRPC  net.Addr
	OpAMP net.Addr
}

// Listeners returns the active set of listeners for this server.
func (o *OtelFleet) Listeners() Listeners {
	l := Listeners{
		HTTP: o.server.HTTPListenAddr(),
		GRPC: o.server.GRPCListenAddr(),
	}
	if o.opampServer != nil {
		l.OpAMP = o.opampServer.Addr()
	}
	return l
}

// Shutdown is closed when Run returns.
func (o *OtelFleet) Shutdown() <-chan struct{} {
	return o.shutdownC
}

func (o *OtelFleet) Run(ctx context.Context) error {
	defer close(o.shutdownC)
	defer o.serverLog.w.Close()

	svcMap, err := o.mm.InitModuleServices(o.cfg.Services...)
	if err != nil {
		return err
	}
	o.serviceMap = svcMap

	mgr, err := services.NewManager(slices.Collect(maps.Values(svcMap))...)
	if err != nil {
		o.logger.With("err", err).Error("failed to start service manager")
		return err
	}

	servicesFailed := func(service services.Service) {
		mgr.StopAsync()

		for m, s := range svcMap {
			if s == service {
				if service.FailureCase() == modules.ErrStopProcess {
					o.logger.With(
						"module", m,
					).With(
						"error", service.FailureCase(),
					).Info("received stop signal via return error")
				} else {
					o.logger.With(
						"module", m,
					).With(
						"error", service.FailureCase(),
					).Error("module failed")
				}
				return
			}
		}
		o.logger.With("module", "unknown").With("error", service.FailureCase()).Error("module failed")
	}

	mgr.AddListener(services.NewManagerListener(
		func() {},
		func() {},
		servicesFailed,
	))

	handler := signals.NewHandler(o.serverConf.Log)
	signalDone := make(chan struct{})
	go func() {
		defer close(signalDone)
		handler.Loop()
		mgr.StopAsync()
	}()
	defer func() {
		handler.Stop()
		<-signalDone
	}()

	printRoutes(o.server.HTTP, o.logger)
	ctx = logutil.WithContext(ctx, o.logger)
	managerCtx := context.WithoutCancel(ctx)
	if err := mgr.StartAsync(managerCtx); err != nil {
		mgr.StopAsync()
		_ = mgr.AwaitStopped(managerCtx)
		return err
	}
	if err := mgr.AwaitHealthy(managerCtx); err == nil {
		close(o.readyC)
		if err := mgr.AwaitStopped(ctx); err != nil {
			mgr.StopAsync()
		}
	}
	if err := mgr.AwaitStopped(managerCtx); err != nil {
		return err
	}

	if failed := mgr.ServicesByState()[services.Failed]; len(failed) > 0 {
		for _, f := range failed {
			if f.FailureCase() != modules.ErrStopProcess {
				// Details were reported via failure listener before
				return fmt.Errorf("services failed")
			}
		}
	}

	if errors.Is(context.Cause(ctx), contextutil.ErrShutdown) {
		return nil
	}
	return context.Cause(ctx)
}
