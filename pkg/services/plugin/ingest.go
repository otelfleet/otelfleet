package plugin

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/otelfleet/otelfleet/pkg/services/otlp"
)

const maxErrorBody = 4 << 10

// Ingester returns nil when the plugin is disabled.
func (s *Service) Ingester() otlp.Ingester {
	if !s.Enabled() {
		return nil
	}
	return s
}

// Ingest maps plugin 400/413/415 to otlp.ErrInvalid and every other failure,
// including dial errors, to otlp.ErrUnavailable.
func (s *Service) Ingest(ctx context.Context, body []byte, contentEncoding string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, pluginURL.JoinPath(s.spec.ingestPath).String(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: %w", otlp.ErrUnavailable, err)
	}
	// FIXME: we don't handle ProjectID or AccountID yet.
	req.Header.Set("Content-Type", "application/x-protobuf")
	if contentEncoding != "" {
		req.Header.Set("Content-Encoding", contentEncoding)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", otlp.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if isSuccess(resp.StatusCode) {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	return fmt.Errorf("%w: %s: %s", ingestError(resp.StatusCode), resp.Status, bytes.TrimSpace(msg))
}

func isSuccess(code int) bool {
	return code >= 200 && code < 300
}

func ingestError(code int) error {
	switch code {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType:
		return otlp.ErrInvalid
	default:
		return otlp.ErrUnavailable
	}
}
