package otlp

import (
	"context"

	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	"google.golang.org/protobuf/proto"
)

type MetricsServer struct {
	colmetricspb.UnsafeMetricsServiceServer
	signal signal
}

var _ colmetricspb.MetricsServiceServer = (*MetricsServer)(nil)

func newMetricsServer(sink Ingester, observer Observer) *MetricsServer {
	return &MetricsServer{signal: signal{
		name:        "metrics",
		sink:        sink,
		observer:    observer,
		newRequest:  func() proto.Message { return &colmetricspb.ExportMetricsServiceRequest{} },
		newResponse: func() proto.Message { return &colmetricspb.ExportMetricsServiceResponse{} },
	}}
}

func (s *MetricsServer) Export(ctx context.Context, req *colmetricspb.ExportMetricsServiceRequest) (*colmetricspb.ExportMetricsServiceResponse, error) {
	if err := s.signal.export(ctx, req); err != nil {
		return nil, err
	}
	return &colmetricspb.ExportMetricsServiceResponse{}, nil
}
