package otlp

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/otelfleet/otelfleet/pkg/logutil"
	"github.com/otelfleet/otelfleet/pkg/storage/tsdb"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type MetricsServer struct {
	colmetricspb.UnsafeMetricsServiceServer
	sink *metricSink
}

var _ colmetricspb.MetricsServiceServer = (*MetricsServer)(nil)

func newMetricsServer(appender tsdb.Appender) *MetricsServer {
	if appender == nil {
		return &MetricsServer{}
	}
	return &MetricsServer{sink: &metricSink{appender: appender}}
}

func (s *MetricsServer) Export(ctx context.Context, req *colmetricspb.ExportMetricsServiceRequest) (*colmetricspb.ExportMetricsServiceResponse, error) {
	// TODO: direct pb→MetricRow conversion.
	body, err := proto.Marshal(req)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := s.ingest(ctx, body, ""); err != nil {
		return nil, err
	}
	return &colmetricspb.ExportMetricsServiceResponse{}, nil
}

func (s *MetricsServer) ingest(ctx context.Context, body []byte, encoding string) error {
	logutil.FromContext(ctx).With("signal", "metrics").Info("received")
	if s.sink == nil {
		return nil
	}
	return ingestStatus(s.sink.ingest(body, encoding))
}

func (s *MetricsServer) handleProto(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeStatusError(w, status.Error(codes.InvalidArgument, err.Error()))
		return
	}
	if err := s.ingest(r.Context(), data, r.Header.Get("Content-Encoding")); err != nil {
		writeStatusError(w, err)
		return
	}
	writeResponse(w, contentTypePb, proto.Marshal)
}

func (s *MetricsServer) handleJSON(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeStatusError(w, status.Error(codes.InvalidArgument, err.Error()))
		return
	}
	req := &colmetricspb.ExportMetricsServiceRequest{}
	if err := protojson.Unmarshal(data, req); err != nil {
		writeStatusError(w, status.Error(codes.InvalidArgument, err.Error()))
		return
	}
	if _, err := s.Export(r.Context(), req); err != nil {
		writeStatusError(w, err)
		return
	}
	writeResponse(w, contentTypeJSON, protojson.Marshal)
}

func writeResponse(w http.ResponseWriter, contentType string, marshal func(proto.Message) ([]byte, error)) {
	data, err := marshal(&colmetricspb.ExportMetricsServiceResponse{})
	if err != nil {
		writeStatusError(w, status.Error(codes.Internal, err.Error()))
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeStatusError(w http.ResponseWriter, err error) {
	w.WriteHeader(httpStatus(status.Code(err)))
	_, _ = w.Write([]byte(err.Error()))
}

func httpStatus(code codes.Code) int {
	switch code {
	case codes.InvalidArgument:
		return http.StatusBadRequest
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

func (s *MetricsServer) handleMetricsPost(w http.ResponseWriter, r *http.Request) {
	contentType := r.Header.Get("Content-Type")

	switch contentType {
	case contentTypePb:
		s.handleProto(w, r)
	case contentTypeJSON:
		s.handleJSON(w, r)
	default:
		w.WriteHeader(http.StatusUnsupportedMediaType)
		fmt.Fprintf(w, "unsupported Content-Type %s", contentType)
	}
}
