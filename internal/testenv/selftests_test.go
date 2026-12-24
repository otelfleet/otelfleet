package testenv_test

import (
	"bytes"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/internal/testenv"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/server"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestValidConfig(t *testing.T) {
	cfg := &config.Config{
		HTTPListenAddr: "127.0.0.1:0",
		GRPCListenAddr: "127.0.0.1:0",
		Services:       []string{"storage"},
		StorageConfig: &config.StorageConfig{
			File: &config.StorageConfigFilesystem{Path: "memory://"},
		},
	}
	cfg.Sanitize()

	env := testenv.New(t, testenv.NewDefaultConfig(), cfg)
	env.Start(t)
	require.NoError(t, env.WaitForReady(t.Context()))
	require.NoError(t, env.Stop(t.Context()))
}

func TestServerOptions(t *testing.T) {
	cfg := &config.Config{
		HTTPListenAddr: "127.0.0.1:0",
		GRPCListenAddr: "127.0.0.1:0",
		Services:       []string{"gateway"},
		StorageConfig: &config.StorageConfig{
			File: &config.StorageConfigFilesystem{Path: "memory://"},
		},
		OpAMP: &config.OpAMPConfig{
			ListenAddr: "127.0.0.1:0",
		},
	}
	cfg.Sanitize()
	slogOut := &syncBuffer{}
	serverLogOut := &syncBuffer{}

	env := testenv.New(t, testenv.NewDefaultConfig(), cfg,
		server.WithLogger(slog.New(slog.NewTextHandler(slogOut, nil))),
		server.WithLogWriter(serverLogOut),
	)
	env.Start(t)
	require.NoError(t, env.WaitForReady(t.Context()))

	require.NoError(t, env.Stop(t.Context()))
	assert.Contains(t, slogOut.String(), "starting opamp server")
	assert.NotEmpty(t, serverLogOut.String())
}
