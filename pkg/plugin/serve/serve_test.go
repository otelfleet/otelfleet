package serve

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pluginv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/plugin/v1alpha1"
)

type fakePlugin struct {
	starts atomic.Int32
	stops  atomic.Int32
}

func (f *fakePlugin) Start(*pluginv1alpha1.StartRequest) (http.Handler, string, error) {
	f.starts.Add(1)
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}), "test", nil
}

func (f *fakePlugin) Stop() error {
	f.stops.Add(1)
	return nil
}

func startServer(t *testing.T) (*server, *fakePlugin, string) {
	t.Helper()
	fake := &fakePlugin{}
	s := newServer(fake)
	socket := filepath.Join(t.TempDir(), "http.sock")
	resp, err := s.Start(context.Background(), &pluginv1alpha1.StartRequest{SocketPath: socket})
	require.NoError(t, err)
	assert.Equal(t, "test", resp.GetVersion())
	return s, fake, socket
}

func get(socket string) (*http.Response, error) {
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
	}}
	return client.Get("http://plugin/")
}

func TestServer(t *testing.T) {
	t.Parallel()
	t.Run("serves handler on socket", func(t *testing.T) {
		_, _, socket := startServer(t)
		resp, err := get(socket)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, "ok", string(body))
	})

	t.Run("second start fails precondition", func(t *testing.T) {
		s, fake, _ := startServer(t)
		_, err := s.Start(context.Background(), &pluginv1alpha1.StartRequest{SocketPath: filepath.Join(t.TempDir(), "other.sock")})
		assert.Equal(t, codes.FailedPrecondition, status.Code(err))
		assert.EqualValues(t, 1, fake.starts.Load())
	})

	for _, tc := range []struct {
		name string
		stop func(s *server) error
	}{
		{
			name: "stop rpc",
			stop: func(s *server) error {
				_, err := s.Stop(context.Background(), &pluginv1alpha1.StopRequest{})
				return err
			},
		},
		{
			name: "sigterm",
			stop: func(s *server) error {
				sigC := make(chan os.Signal, 1)
				sigC <- syscall.SIGTERM
				return s.stopOnSignal(sigC)
			},
		},
	} {
		t.Run(tc.name+" stops http and plugin once", func(t *testing.T) {
			s, fake, socket := startServer(t)
			require.NoError(t, tc.stop(s))
			require.NoError(t, tc.stop(s))
			assert.EqualValues(t, 1, fake.stops.Load())
			_, err := get(socket)
			assert.Error(t, err)
		})
	}

	t.Run("stop before start is a no-op", func(t *testing.T) {
		fake := &fakePlugin{}
		s := newServer(fake)
		_, err := s.Stop(context.Background(), &pluginv1alpha1.StopRequest{})
		require.NoError(t, err)
		assert.EqualValues(t, 0, fake.stops.Load())
	})
}
