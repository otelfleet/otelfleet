package otlp

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/otelfleet/otelfleet/pkg/logutil"
)

// signal is the gRPC and HTTP ingest path shared by every OTLP signal with a sink.
// The sink always receives protobuf: JSON bodies are decoded and re-encoded.
type signal struct {
	name        string
	sink        Ingester
	observer    Observer
	newRequest  func() proto.Message
	newResponse func() proto.Message
}

type httpCodec struct {
	encodings  map[string]bool
	ingestBody func(s *signal, body []byte, encoding string) (pb []byte, pbEncoding string, err error)
	marshal    func(proto.Message) ([]byte, error)
}

var httpCodecs = map[string]httpCodec{
	contentTypePb: {
		encodings:  map[string]bool{"": true, "gzip": true, "zstd": true, "snappy": true, "deflate": true},
		ingestBody: (*signal).forwardProto,
		marshal:    proto.Marshal,
	},
	contentTypeJSON: {
		encodings:  map[string]bool{"": true, "gzip": true},
		ingestBody: (*signal).decodeJSON,
		marshal:    protojson.Marshal,
	},
}

func (s *signal) forwardProto(body []byte, encoding string) ([]byte, string, error) {
	return body, encoding, nil
}

func (s *signal) decodeJSON(body []byte, encoding string) ([]byte, string, error) {
	if encoding == "gzip" {
		var err error
		if body, err = gunzip(body); err != nil {
			return nil, "", err
		}
	}
	req := s.newRequest()
	if err := protojson.Unmarshal(body, req); err != nil {
		return nil, "", err
	}
	pb, err := proto.Marshal(req)
	return pb, "", err
}

func gunzip(body []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func (s *signal) export(ctx context.Context, req proto.Message) error {
	body, err := proto.Marshal(req)
	if err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return s.ingest(ctx, body, "")
}

func (s *signal) ingest(ctx context.Context, body []byte, encoding string) error {
	logutil.FromContext(ctx).With("signal", s.name).Info("received")
	if s.sink != nil {
		if err := s.sink.Ingest(ctx, body, encoding); err != nil {
			return ingestStatus(err)
		}
	}
	if s.observer != nil {
		s.observer.Observe(body, encoding)
	}
	return nil
}

func (s *signal) handlePost(w http.ResponseWriter, r *http.Request) {
	contentType := r.Header.Get("Content-Type")
	encoding := r.Header.Get("Content-Encoding")
	codec, ok := httpCodecs[contentType]
	if !ok {
		writeUnsupportedMediaType(w, "Content-Type", contentType)
		return
	}
	if !codec.encodings[encoding] {
		writeUnsupportedMediaType(w, "Content-Encoding", encoding)
		return
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeStatusError(w, status.Error(codes.InvalidArgument, err.Error()))
		return
	}
	body, bodyEncoding, err := codec.ingestBody(s, data, encoding)
	if err != nil {
		writeStatusError(w, status.Error(codes.InvalidArgument, err.Error()))
		return
	}
	if err := s.ingest(r.Context(), body, bodyEncoding); err != nil {
		writeStatusError(w, err)
		return
	}
	s.writeResponse(w, contentType, codec.marshal)
}

func (s *signal) writeResponse(w http.ResponseWriter, contentType string, marshal func(proto.Message) ([]byte, error)) {
	data, err := marshal(s.newResponse())
	if err != nil {
		writeStatusError(w, status.Error(codes.Internal, err.Error()))
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeUnsupportedMediaType(w http.ResponseWriter, header, value string) {
	w.WriteHeader(http.StatusUnsupportedMediaType)
	fmt.Fprintf(w, "unsupported %s %q", header, value)
}

func writeStatusError(w http.ResponseWriter, err error) {
	w.WriteHeader(grpcToHTTP(status.Code(err)))
	_, _ = w.Write([]byte(err.Error()))
}

func grpcToHTTP(code codes.Code) int {
	switch code {
	case codes.InvalidArgument:
		return http.StatusBadRequest
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
