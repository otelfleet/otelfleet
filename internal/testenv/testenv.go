package testenv

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/server"
	"github.com/otelfleet/otelfleet/pkg/util/contextutil"
	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

type T interface {
	require.TestingT
	Context() context.Context
}

type Environment struct {
	cfg *config.Config

	envCfg Config

	srv atomic.Pointer[server.OtelFleet]

	ca context.CancelCauseFunc

	started atomic.Bool
	runErr  error
	runDone chan struct{}
	opts    []server.Option
}

type Config struct {
	StartupTimeout  time.Duration
	ShutdownTimeout time.Duration
}

func NewDefaultConfig() Config {
	return Config{
		StartupTimeout:  time.Second * 30,
		ShutdownTimeout: time.Second * 30,
	}
}

// New retains cfg for exclusive use by the environment from Start through Stop.
func New(t T, envCfg Config, cfg *config.Config, opts ...server.Option) *Environment {
	if err := cfg.Validate(); err != nil {
		require.Fail(t, fmt.Sprintf("config validation failed : %s", err))
	}
	return &Environment{cfg: cfg, envCfg: envCfg, opts: opts, runDone: make(chan struct{})}
}

func (e *Environment) Start(t T) {
	if e.started.Load() {
		require.Fail(t, "server already started")
	}
	e.started.Store(true)
	ctx, ca := context.WithCancelCause(t.Context())
	e.ca = ca
	if e.cfg == nil {
		require.Fail(t, "no config provided")
	}

	opts := append([]server.Option{server.WithPrometheusRegistry(prometheus.NewRegistry())}, e.opts...)
	srv, err := server.New(*e.cfg, noopTracers{}, opts...)
	if err != nil {
		require.Fail(t, fmt.Sprintf("constructing otelfleet:  %s", err))
	}
	e.srv.Store(srv)
	e.start(t, ctx)
}

func (e *Environment) start(t T, runCtx context.Context) {
	go func() {
		defer close(e.runDone)
		err := e.srv.Load().Run(runCtx)
		e.runErr = err
		if err == nil || errors.Is(err, context.Canceled) {
			return
		}
		assert.Fail(t, fmt.Sprintf("otelfleet unexpectedly exited: %v", err))
	}()
}

func (e *Environment) WaitForReady(ctx context.Context) error {
	if e.srv.Load() == nil {
		return fmt.Errorf("wait for ready called before start")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(e.envCfg.StartupTimeout):
		return fmt.Errorf("timeout waiting for otelfleet to be ready")
	case <-e.shutdown():
		return fmt.Errorf("otelfleet exited before becoming ready")
	case <-e.ready():
		return nil
	}
}

func (e *Environment) Listeners() server.Listeners {
	return e.srv.Load().Listeners()
}

func (e *Environment) HTTPURL() string {
	return "http://" + e.Listeners().HTTP.String()
}

func (e *Environment) OpAMPURL() string {
	return "ws://" + e.Listeners().OpAMP.String() + e.cfg.OpAMP.ListenPath
}

func (e *Environment) ready() <-chan struct{} {
	return e.srv.Load().Ready()
}

func (e *Environment) runEnded() <-chan struct{} {
	return e.runDone
}

func (e *Environment) runFailure() error {
	select {
	case <-e.runDone:
		if e.runErr != nil && !errors.Is(e.runErr, context.Canceled) {
			return e.runErr
		}
	default:
	}
	return nil
}

func (e *Environment) shutdown() <-chan struct{} {
	return e.srv.Load().Shutdown()
}

func (e *Environment) Stop(ctx context.Context) error {
	e.ca(contextutil.ErrShutdown)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(e.envCfg.ShutdownTimeout):
		return fmt.Errorf("timeout waiting for otelfleet shutdown: %w", context.DeadlineExceeded)
	case <-e.shutdown():
		return nil
	}
}

type noopTracers struct{}

func (noopTracers) Provider(serviceutil.Module) trace.TracerProvider {
	return noop.NewTracerProvider()
}
