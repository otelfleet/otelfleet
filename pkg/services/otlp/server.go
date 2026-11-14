package otlp

import (
	"context"
	"net/http"
	"path"

	"github.com/grafana/dskit/services"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	"github.com/otelfleet/otelfleet/pkg/config"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/storage/tsdb"
	collogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltracespb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

const (
	contentTypePb   = "application/x-protobuf"
	contentTypeJSON = "application/json"
)

type Server struct {
	traceServer   *TracesServer
	metricsServer *MetricsServer
	logsServer    *LogsServer

	config *config.OTLPConfig
	services.Service
	authenticator authenticator.Authenticator
}

var _ otelfleet_svc.HTTPService = (*Server)(nil)
var _ otelfleet_svc.GRPCService = (*Server)(nil)

func NewServer(
	config *config.OTLPConfig,
	authenticator authenticator.Authenticator,
	appender tsdb.Appender,
) *Server {
	s := &Server{
		traceServer:   &TracesServer{},
		metricsServer: newMetricsServer(appender),
		logsServer:    &LogsServer{},
		config:        config,
		authenticator: authenticator,
	}

	s.Service = services.NewBasicService(s.start, s.running, s.stop)
	return s
}

func (s *Server) start(context.Context) error {
	return nil
}

func (s *Server) running(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (s *Server) stop(error) error {
	return nil
}

func (s *Server) ConfigureGRPC(reg otelfleet_svc.GRPCRegistrar) {
	reg = reg.WithAuth(otelfleet_svc.AuthPolicy{Authenticator: s.authenticator})
	reg.RegisterService(&colmetricspb.MetricsService_ServiceDesc, s.metricsServer)
	reg.RegisterService(&coltracespb.TraceService_ServiceDesc, s.traceServer)
	reg.RegisterService(&collogspb.LogsService_ServiceDesc, s.logsServer)
}

func (s *Server) ConfigureHTTP(reg otelfleet_svc.HTTPRegistrar) {
	reg = reg.WithAuth(otelfleet_svc.AuthPolicy{Authenticator: s.authenticator})
	register := func(route string, next http.Handler) {
		reg.Handle(route, next)
	}
	register(
		path.Join(s.config.BasePath, s.config.MetricsAPIPath),
		http.HandlerFunc(s.metricsServer.handleMetricsPost),
	)
	register(
		path.Join(s.config.BasePath, s.config.LogsAPIPath),
		http.HandlerFunc(s.logsServer.handleLogsPost),
	)
	register(
		path.Join(s.config.BasePath, s.config.TraceAPIPath),
		http.HandlerFunc(s.traceServer.handleTracePost),
	)
}
