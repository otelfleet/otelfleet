package testenv_test

import (
	"testing"

	"github.com/otelfleet/otelfleet/internal/testenv"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/stretchr/testify/require"
)

func TestValidConfig(t *testing.T) {
	cfg := &config.Config{
		HttpListenAddr: "127.0.0.1:0",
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
