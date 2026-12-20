package otlp

import (
	"context"

	coltracespb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

type TracesServer struct {
	coltracespb.UnsafeTraceServiceServer
	signal signal
}

var _ coltracespb.TraceServiceServer = (*TracesServer)(nil)

func newTracesServer(sink Ingester) *TracesServer {
	return &TracesServer{signal: signal{
		name:        "traces",
		sink:        sink,
		newRequest:  func() proto.Message { return &coltracespb.ExportTraceServiceRequest{} },
		newResponse: func() proto.Message { return &coltracespb.ExportTraceServiceResponse{} },
	}}
}

func (s *TracesServer) Export(ctx context.Context, req *coltracespb.ExportTraceServiceRequest) (*coltracespb.ExportTraceServiceResponse, error) {
	if err := s.signal.export(ctx, req); err != nil {
		return nil, err
	}
	return &coltracespb.ExportTraceServiceResponse{}, nil
}
