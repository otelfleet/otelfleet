package otlp

import (
	"context"

	collogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	"google.golang.org/protobuf/proto"
)

type LogsServer struct {
	collogspb.UnsafeLogsServiceServer
	signal signal
}

var _ collogspb.LogsServiceServer = (*LogsServer)(nil)

func newLogsServer(sink Ingester) *LogsServer {
	return &LogsServer{signal: signal{
		name:        "logs",
		sink:        sink,
		newRequest:  func() proto.Message { return &collogspb.ExportLogsServiceRequest{} },
		newResponse: func() proto.Message { return &collogspb.ExportLogsServiceResponse{} },
	}}
}

func (s *LogsServer) Export(ctx context.Context, req *collogspb.ExportLogsServiceRequest) (*collogspb.ExportLogsServiceResponse, error) {
	if err := s.signal.export(ctx, req); err != nil {
		return nil, err
	}
	return &collogspb.ExportLogsServiceResponse{}, nil
}
