//go:build integration

package plugin_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pluginv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/plugin/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/plugin"
	"github.com/otelfleet/otelfleet/pkg/plugin/serve"
)

// TestMain serves fakePlugin when plugin.Open runs the test binary as a plugin.
func TestMain(m *testing.M) {
	if os.Getenv(plugin.Handshake.MagicCookieKey) != "" {
		serve.Serve(fakePlugin{})
		return
	}
	os.Exit(m.Run())
}

type fakePlugin struct{}

func (fakePlugin) Start(*pluginv1alpha1.StartRequest) (http.Handler, string, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/echo", echo)
	mux.HandleFunc("/exit", func(http.ResponseWriter, *http.Request) { os.Exit(1) })
	return mux, "test", nil
}

func (fakePlugin) Stop() error { return nil }

// echo sends its response headers before reading the request body.
func echo(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.EnableFullDuplex()
	_ = rc.Flush()
	_, _ = io.Copy(w, r.Body)
}

func open(t *testing.T, path string) (*plugin.Client, error) {
	t.Helper()
	// a unix socket path has a hard limit of about ~100 characters
	// depending on the operating system
	//nolint:usetesting
	tmp, err := os.MkdirTemp("", "p")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(tmp)) })
	t.Setenv("TMPDIR", tmp)
	return plugin.Open(context.Background(), plugin.Options{
		Kind:      plugin.KindMetrics,
		Plugin:    path,
		DataPath:  t.TempDir(),
		Retention: time.Hour,
		Logger:    slog.New(slog.DiscardHandler),
	})
}

func openFake(t *testing.T) (*plugin.Client, error) {
	t.Helper()
	self, err := os.Executable()
	require.NoError(t, err)
	return open(t, self)
}

func post(c *plugin.Client, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPost, "http://plugin"+path, body)
	if err != nil {
		return nil, err
	}
	return c.Transport().RoundTrip(req)
}

func assertNoSocketDir(t *testing.T) {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(os.TempDir(), "otelfleet-plugin-*"))
	require.NoError(t, err)
	assert.Empty(t, dirs)
}

func TestClient(t *testing.T) {
	t.Run("round trip", func(t *testing.T) {
		c, err := openFake(t)
		require.NoError(t, err)
		require.NoError(t, c.Ping())
		assert.Equal(t, "test", c.Version())

		resp, err := post(c, "/echo", strings.NewReader("foo"))
		require.NoError(t, err)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		assert.Equal(t, "foo", string(body))

		assert.NoError(t, c.Close(context.Background()))
		assertNoSocketDir(t)
	})

	t.Run("close waits for in-flight request", func(t *testing.T) {
		c, err := openFake(t)
		require.NoError(t, err)
		pr, pw := io.Pipe()
		resp, err := post(c, "/echo", pr)
		require.NoError(t, err)

		closedC := make(chan error, 1)
		go func() { closedC <- c.Close(context.Background()) }()
		require.Eventually(t, func() bool {
			probe, err := post(c, "/echo", nil)
			if err != nil {
				return true
			}
			_ = probe.Body.Close()
			return false
		}, 10*time.Second, time.Millisecond, "plugin still accepts requests")
		assert.Empty(t, closedC, "Close returned with a request in flight")

		_, err = io.WriteString(pw, "foo")
		require.NoError(t, err)
		require.NoError(t, pw.Close())
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		assert.Equal(t, "foo", string(body))
		assert.NoError(t, <-closedC)
		assertNoSocketDir(t)
	})

	t.Run("plugin exit closes exited", func(t *testing.T) {
		c, err := openFake(t)
		require.NoError(t, err)
		_, err = post(c, "/exit", nil)
		require.Error(t, err)

		select {
		case <-c.Exited():
		case <-time.After(10 * time.Second):
			assert.Fail(t, "Exited not closed after plugin exit")
		}
		assert.Error(t, c.Close(context.Background()))
		assertNoSocketDir(t)
	})
}

func TestOpenFails(t *testing.T) {
	t.Run("missing binary", func(t *testing.T) {
		_, err := open(t, filepath.Join(t.TempDir(), "missing"))
		assert.Error(t, err)
		assertNoSocketDir(t)
	})

	t.Run("handshake cookie mismatch", func(t *testing.T) {
		orig := plugin.Handshake
		t.Cleanup(func() { plugin.Handshake = orig })
		plugin.Handshake.MagicCookieValue = "mismatch"
		_, err := openFake(t)
		assert.Error(t, err)
		assertNoSocketDir(t)
	})
}
