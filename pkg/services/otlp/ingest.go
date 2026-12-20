package otlp

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Ingester receives OTLP protobuf bodies compressed per contentEncoding.
// Delivery is best effort; ErrUnavailable tells exporters to retry.
//
// TODO : we need to differentiate between collector metrics and our layered metrics.
// Layered metrics are allowed to have certain attributes, while collector metrics will be stripped of those attributes.
type Ingester interface {
	Ingest(ctx context.Context, body []byte, contentEncoding string) error
}

// Observe must not block or retain body beyond the call; body is shared with the Ingester.
type Observer interface {
	Observe(body []byte, contentEncoding string)
}

// Sinks with a nil Ingester accept and discard that signal.
// MetricsObserver sees every metrics body the Metrics sink accepted.
type Sinks struct {
	Metrics         Ingester
	Logs            Ingester
	Traces          Ingester
	MetricsObserver Observer
}

var (
	ErrInvalid     = errors.New("invalid payload")
	ErrUnavailable = errors.New("ingest unavailable")
)

func ingestStatus(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ErrUnavailable):
		return status.Error(codes.Unavailable, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}
