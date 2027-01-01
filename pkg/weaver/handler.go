package weaver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	"google.golang.org/protobuf/proto"
)

const (
	metricsPath         = "/v1/metrics"
	protobufContentType = "application/x-protobuf"
)

func NewHandler(check func(context.Context, *colmetricspb.ExportMetricsServiceRequest) ([]Finding, error)) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+metricsPath, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req := &colmetricspb.ExportMetricsServiceRequest{}
		if err := proto.Unmarshal(body, req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		findings, err := check(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(findings)
	})
	return mux
}
