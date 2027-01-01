package testenv

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/protobuf/types/known/durationpb"

	bootstrapv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/bootstrap/v1alpha1"
	bootstrapconnect "github.com/otelfleet/otelfleet/pkg/api/bootstrap/v1alpha1/v1alpha1connect"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/server"
	"github.com/otelfleet/otelfleet/pkg/util/contextutil"
	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
)

type T interface {
	require.TestingT
	Context() context.Context
}

type Environment struct {
	cfg *config.Config

	envCfg     Config
	httpClient *http.Client

	srv atomic.Pointer[server.OtelFleet]

	ca context.CancelCauseFunc

	started atomic.Bool
	runErr  error
	runDone chan struct{}
	opts    []server.Option
}

const bootstrapTokenTTL = 24 * time.Hour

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
	return &Environment{
		cfg:        cfg,
		envCfg:     envCfg,
		opts:       opts,
		runDone:    make(chan struct{}),
		httpClient: &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()},
	}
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
	e.start(ctx, t)
}

func (e *Environment) start(runCtx context.Context, t T) {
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

func (e *Environment) HTTPClient() *http.Client {
	return e.httpClient
}

func (e *Environment) HTTPURL() string {
	return "http://" + e.Listeners().HTTP.String()
}

func (e *Environment) OpAMPURL() string {
	return "ws://" + e.Listeners().OpAMP.String() + e.cfg.OpAMP.ListenPath
}

// CreateBootstrapToken creates a bootstrap token through the token API and
// returns it encoded as <id>.<secret>, for the OpAMP X-Token header. The token
// API rejects the request when the server has OIDC enabled.
func (e *Environment) CreateBootstrapToken(ctx context.Context) (string, error) {
	client := bootstrapconnect.NewTokenServiceClient(e.HTTPClient(), e.HTTPURL())
	resp, err := client.CreateToken(ctx, connect.NewRequest(&bootstrapv1alpha1.CreateTokenRequest{
		TTL: durationpb.New(bootstrapTokenTTL),
	}))
	if err != nil {
		return "", fmt.Errorf("creating bootstrap token: %w", err)
	}
	return resp.Msg.GetID() + "." + resp.Msg.GetSecret(), nil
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
	defer e.httpClient.CloseIdleConnections()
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
