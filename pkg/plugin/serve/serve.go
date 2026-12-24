// Package serve is the plugin-side runtime shared by every plugin binary.
package serve

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/hashicorp/go-hclog"
	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pluginv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/plugin/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/plugin"
)

// Plugin may be started once per process.
type Plugin interface {
	Start(req *pluginv1alpha1.StartRequest) (http.Handler, string, error)
	Stop() error
}

// Serve blocks until the parent kills the plugin. SIGTERM stops the plugin
// through the same path as the Stop RPC, then exits.
func Serve(p Plugin) {
	s := newServer(p)
	sigC := make(chan os.Signal, 1)
	signal.Notify(sigC, syscall.SIGTERM)
	go s.exitOnSignal(sigC)
	goplugin.Serve(&goplugin.ServeConfig{
		HandshakeConfig: plugin.Handshake,
		Plugins:         plugin.NewPluginSet(s),
		GRPCServer:      goplugin.DefaultGRPCServer,
		Logger:          hclog.New(&hclog.LoggerOptions{Level: hclog.Warn, JSONFormat: true, Output: os.Stderr}),
	})
}

type server struct {
	pluginv1alpha1.UnimplementedPluginServer
	impl Plugin

	mu         sync.Mutex
	started    bool
	stopped    bool
	httpServer *http.Server
}

func newServer(p Plugin) *server {
	return &server{impl: p}
}

func (s *server) Start(_ context.Context, req *pluginv1alpha1.StartRequest) (*pluginv1alpha1.StartResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return nil, status.Error(codes.FailedPrecondition, "plugin already started")
	}
	s.started = true

	ln, err := net.Listen("unix", req.GetSocketPath())
	if err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("listen on %s: %s", req.GetSocketPath(), err))
	}
	handler, version, err := s.impl.Start(req)
	if err != nil {
		_ = ln.Close()
		return nil, status.Error(codes.Internal, err.Error())
	}
	s.httpServer = &http.Server{Handler: handler}
	go func() { _ = s.httpServer.Serve(ln) }()
	return &pluginv1alpha1.StartResponse{Version: version}, nil
}

func (s *server) Stop(ctx context.Context, _ *pluginv1alpha1.StopRequest) (*pluginv1alpha1.StopResponse, error) {
	if err := s.stop(ctx); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &pluginv1alpha1.StopResponse{}, nil
}

// stop waits for in-flight HTTP requests before stopping the plugin.
func (s *server) stop(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.isServingLocked() {
		return nil
	}
	s.stopped = true
	return errors.Join(s.httpServer.Shutdown(ctx), s.impl.Stop())
}

func (s *server) isServingLocked() bool {
	return s.httpServer != nil && !s.stopped
}

func (s *server) stopOnSignal(sigC <-chan os.Signal) error {
	<-sigC
	return s.stop(context.Background())
}

func (s *server) exitOnSignal(sigC <-chan os.Signal) {
	if err := s.stopOnSignal(sigC); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}
