package otlp

import (
	"context"
	"net/http"
	"path"

	"github.com/grafana/dskit/services"
	collogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltracespb "go.opentelemetry.io/proto/otlp/collector/trace/v1"

	"github.com/otelfleet/otelfleet/pkg/config"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
)

const (
	contentTypePb   = "application/x-protobuf"
	contentTypeJSON = "application/json"
)

type Server struct {
	tracesServer  *TracesServer
	metricsServer *MetricsServer
	logsServer    *LogsServer

	config *config.OTLPConfig
	services.Service
}

var (
	_ otelfleet_svc.HTTPService = (*Server)(nil)
	_ otelfleet_svc.GRPCService = (*Server)(nil)
)

func NewServer(
	config *config.OTLPConfig,
	sinks Sinks,
) *Server {
	s := &Server{
		tracesServer:  newTracesServer(sinks.Traces),
		metricsServer: newMetricsServer(sinks.Metrics, sinks.MetricsObserver),
		logsServer:    newLogsServer(sinks.Logs),
		config:        config,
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
	reg.RegisterService(&colmetricspb.MetricsService_ServiceDesc, s.metricsServer)
	reg.RegisterService(&coltracespb.TraceService_ServiceDesc, s.tracesServer)
	reg.RegisterService(&collogspb.LogsService_ServiceDesc, s.logsServer)
}

func (s *Server) ConfigureHTTP(reg otelfleet_svc.HTTPRegistrar) {
	register := func(route string, next http.Handler) {
		reg.Handle(route, next)
	}
	register(
		path.Join(s.config.BasePath, s.config.MetricsAPIPath),
		http.HandlerFunc(s.metricsServer.signal.handlePost),
	)
	register(
		path.Join(s.config.BasePath, s.config.LogsAPIPath),
		http.HandlerFunc(s.logsServer.signal.handlePost),
	)
	register(
		path.Join(s.config.BasePath, s.config.TraceAPIPath),
		http.HandlerFunc(s.tracesServer.signal.handlePost),
	)
}
