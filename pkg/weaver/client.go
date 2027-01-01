package weaver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	"google.golang.org/protobuf/proto"
)

// Process is a running weaver plugin.
type Process interface {
	Transport() http.RoundTripper
	Exited() <-chan struct{}
	Version() string
	Close(ctx context.Context) error
}

// Client checks metrics with a weaver plugin process.
type Client struct {
	process   Process
	onFinding func(Finding)
}

var _ Checker = (*Client)(nil)

func NewClient(p Process, onFinding func(Finding)) *Client {
	return &Client{process: p, onFinding: onFinding}
}

func (c *Client) CheckMetrics(ctx context.Context, req *colmetricspb.ExportMetricsServiceRequest) error {
	body, err := proto.Marshal(req)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://plugin"+metricsPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", protobufContentType)
	resp, err := c.process.Transport().RoundTrip(httpReq)
	if err != nil {
		return fmt.Errorf("weaver plugin: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, err := io.ReadAll(resp.Body)
		if err != nil {
			return fmt.Errorf("weaver plugin: %s: %w", resp.Status, err)
		}
		return fmt.Errorf("weaver plugin: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	var findings []Finding
	if err := json.NewDecoder(resp.Body).Decode(&findings); err != nil {
		return fmt.Errorf("decoding weaver findings: %w", err)
	}
	for _, f := range findings {
		c.onFinding(f)
	}
	return nil
}

func (c *Client) Version(context.Context) (string, error) {
	return c.process.Version(), nil
}

func (c *Client) Exited() <-chan struct{} {
	return c.process.Exited()
}

func (c *Client) Close(ctx context.Context) error {
	return c.process.Close(ctx)
}
