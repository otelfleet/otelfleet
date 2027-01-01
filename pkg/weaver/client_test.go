package weaver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	"google.golang.org/protobuf/proto"

	"github.com/otelfleet/otelfleet/pkg/testutil/otlptestutil"
)

type fakeProcess struct {
	transport http.RoundTripper
	exitedC   chan struct{}
	closeErr  error
}

func (p *fakeProcess) Transport() http.RoundTripper { return p.transport }
func (p *fakeProcess) Exited() <-chan struct{}      { return p.exitedC }
func (p *fakeProcess) Version() string              { return "0.0.0" }
func (p *fakeProcess) Close(context.Context) error  { return p.closeErr }

type checkFunc = func(context.Context, *colmetricspb.ExportMetricsServiceRequest) ([]Finding, error)

func serveCheck(t *testing.T, check checkFunc) (*httptest.Server, *fakeProcess) {
	t.Helper()
	srv := httptest.NewServer(NewHandler(check))
	t.Cleanup(srv.Close)
	transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, srv.Listener.Addr().String())
	}}
	t.Cleanup(transport.CloseIdleConnections)
	return srv, &fakeProcess{transport: transport}
}

func TestClient(t *testing.T) {
	t.Parallel()
	sent := otlptestutil.MetricsRequest(otlptestutil.ResourceMetrics("foo", otlptestutil.Gauge("bar", "s", nil)))
	finding := Finding{
		Resource: map[string]string{"service.name": "foo"},
		ID:       "bar",
		Level:    LevelViolation,
		Context:  map[string]string{"unit": "s"},
		Count:    2,
	}

	t.Run("reports findings", func(t *testing.T) {
		_, process := serveCheck(t, func(_ context.Context, req *colmetricspb.ExportMetricsServiceRequest) ([]Finding, error) {
			assert.True(t, proto.Equal(sent, req))
			return []Finding{finding}, nil
		})
		var got []Finding
		c := NewClient(process, func(f Finding) { got = append(got, f) })
		require.NoError(t, c.CheckMetrics(t.Context(), sent))
		assert.Equal(t, []Finding{finding}, got)
	})

	t.Run("failed check", func(t *testing.T) {
		errCheck := errors.New("check failed")
		_, process := serveCheck(t, func(context.Context, *colmetricspb.ExportMetricsServiceRequest) ([]Finding, error) {
			return []Finding{finding}, errCheck
		})
		var got []Finding
		c := NewClient(process, func(f Finding) { got = append(got, f) })
		assert.ErrorContains(t, c.CheckMetrics(t.Context(), sent), errCheck.Error())
		assert.Empty(t, got)
	})

	t.Run("bad body", func(t *testing.T) {
		srv, _ := serveCheck(t, func(context.Context, *colmetricspb.ExportMetricsServiceRequest) ([]Finding, error) {
			assert.Fail(t, "bad body was checked")
			return nil, nil
		})
		resp, err := srv.Client().Post(srv.URL+metricsPath, protobufContentType, strings.NewReader("foo"))
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("cancel cancels the check", func(t *testing.T) {
		started := make(chan struct{})
		canceled := make(chan struct{})
		_, process := serveCheck(t, func(ctx context.Context, _ *colmetricspb.ExportMetricsServiceRequest) ([]Finding, error) {
			close(started)
			<-ctx.Done()
			close(canceled)
			return nil, ctx.Err()
		})
		c := NewClient(process, func(Finding) {})
		ctx, cancel := context.WithCancel(t.Context())
		errC := make(chan error, 1)
		go func() { errC <- c.CheckMetrics(ctx, sent) }()
		<-started
		cancel()
		assert.ErrorIs(t, <-errC, context.Canceled)
		<-canceled
	})

	t.Run("process state", func(t *testing.T) {
		errClose := errors.New("close failed")
		process := &fakeProcess{exitedC: make(chan struct{}), closeErr: errClose}
		c := NewClient(process, func(Finding) {})
		version, err := c.Version(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "0.0.0", version)
		assert.ErrorIs(t, c.Close(t.Context()), errClose)
		close(process.exitedC)
		<-c.Exited()
	})
}
