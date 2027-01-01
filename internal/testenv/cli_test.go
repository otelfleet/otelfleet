package testenv

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/config"
)

func TestFindRepoRoot(t *testing.T) {
	t.Parallel()
	root, err := findRepoRoot()

	require.NoError(t, err)
	want, err := filepath.Abs("../..")
	require.NoError(t, err)
	assert.Equal(t, want, root)
}

func TestFindRepoRootWithoutModule(t *testing.T) {
	t.Chdir(t.TempDir())

	_, err := findRepoRoot()

	assert.Error(t, err)
}

func TestLoadConfig(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	valid := filepath.Join(dir, "valid.yaml")
	require.NoError(t, os.WriteFile(valid, []byte("http_listen_addr: 127.0.0.1:1\n"), 0o600))
	invalid := filepath.Join(dir, "invalid.yaml")
	require.NoError(t, os.WriteFile(invalid, []byte("services: [\n"), 0o600))

	cfg, err := loadConfig(valid)
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:1", cfg.HTTPListenAddr)

	_, err = loadConfig(invalid)
	assert.ErrorContains(t, err, "decoding config file")

	_, err = loadConfig(filepath.Join(dir, "missing.yaml"))
	assert.ErrorContains(t, err, "reading config file")
}

func TestApplyListenAddrs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		cfg  *config.Config
	}{
		{
			name: "empty config",
			cfg:  &config.Config{},
		},
		{
			name: "config with addresses and advertise addresses",
			cfg: &config.Config{
				HTTPListenAddr:       "0.0.0.0:1",
				GRPCListenAddr:       "0.0.0.0:2",
				GatewayAdvertiseAddr: "example.test:3",
				OpAMP:                &config.OpAMPConfig{ListenAddr: "0.0.0.0:4"},
				OTLP:                 &config.OTLPConfig{AdvertiseAddr: "example.test:5"},
			},
		},
	} {
		applyListenAddrs(tc.cfg, "127.0.0.1:10", "127.0.0.1:11", "127.0.0.1:12")

		assert.Equal(t, "127.0.0.1:10", tc.cfg.HTTPListenAddr, tc.name)
		assert.Equal(t, "127.0.0.1:11", tc.cfg.GRPCListenAddr, tc.name)
		assert.Equal(t, "127.0.0.1:12", tc.cfg.OpAMP.ListenAddr, tc.name)
		assert.Equal(t, "127.0.0.1:10", tc.cfg.GatewayAdvertiseAddr, tc.name)
		assert.Equal(t, "127.0.0.1:10", tc.cfg.OTLP.AdvertiseAddr, tc.name)
	}
}

func TestMoveStorageToRunDir(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		storage *config.StorageConfig
		want    *config.StorageConfig
	}{
		{
			name:    "file",
			storage: &config.StorageConfig{File: &config.StorageConfigFilesystem{Path: "./otelfleet.kv"}},
			want:    &config.StorageConfig{File: &config.StorageConfigFilesystem{Path: "/run/otelfleet.kv"}},
		},
		{
			name: "embedded keeps unset kinds unset",
			storage: &config.StorageConfig{Embedded: &config.StorageConfigEmbedded{
				Metrics: &config.StorageConfigPlugin{Path: "./foo"},
				Traces:  &config.StorageConfigPlugin{Path: "./bar"},
			}},
			want: &config.StorageConfig{Embedded: &config.StorageConfigEmbedded{
				Metrics: &config.StorageConfigPlugin{Path: "/run/otelfleet.tsdb"},
				Traces:  &config.StorageConfigPlugin{Path: "/run/otelfleet.traces"},
			}},
		},
		{
			name:    "client is untouched",
			storage: &config.StorageConfig{Client: &config.StorageConfigClient{}},
			want:    &config.StorageConfig{Client: &config.StorageConfigClient{}},
		},
	} {
		moveStorageToRunDir(tc.storage, "/run")

		assert.Equal(t, tc.want, tc.storage, tc.name)
	}
}

func TestSetPluginDefaults(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		cfg  *config.Config
		want *config.Config
	}{
		{
			name: "empty plugins are filled",
			cfg: &config.Config{
				StorageConfig: &config.StorageConfig{Embedded: &config.StorageConfigEmbedded{
					Metrics: &config.StorageConfigPlugin{},
				}},
				Validation: &config.ValidationConfig{},
			},
			want: &config.Config{
				StorageConfig: &config.StorageConfig{Embedded: &config.StorageConfigEmbedded{
					Metrics: &config.StorageConfigPlugin{Plugin: "/plugins/plugin_metrics"},
				}},
				Validation: &config.ValidationConfig{Plugin: "/plugins/plugin_weaver"},
			},
		},
		{
			name: "set plugins are kept",
			cfg: &config.Config{
				StorageConfig: &config.StorageConfig{Embedded: &config.StorageConfigEmbedded{
					Logs: &config.StorageConfigPlugin{Plugin: "/foo/plugin"},
				}},
				Validation: &config.ValidationConfig{Plugin: "/bar/plugin"},
			},
			want: &config.Config{
				StorageConfig: &config.StorageConfig{Embedded: &config.StorageConfigEmbedded{
					Logs: &config.StorageConfigPlugin{Plugin: "/foo/plugin"},
				}},
				Validation: &config.ValidationConfig{Plugin: "/bar/plugin"},
			},
		},
		{
			name: "validation without embedded storage",
			cfg: &config.Config{
				StorageConfig: &config.StorageConfig{},
				Validation:    &config.ValidationConfig{},
			},
			want: &config.Config{
				StorageConfig: &config.StorageConfig{},
				Validation:    &config.ValidationConfig{Plugin: "/plugins/plugin_weaver"},
			},
		},
		{
			name: "disabled plugins stay disabled",
			cfg:  &config.Config{StorageConfig: &config.StorageConfig{}},
			want: &config.Config{StorageConfig: &config.StorageConfig{}},
		},
	} {
		setPluginDefaults(tc.cfg, "/plugins")

		assert.Equal(t, tc.want, tc.cfg, tc.name)
	}
}

func TestCLITErrorf(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	cli := &cliT{
		ctx:    context.Background(),
		logger: slog.New(slog.NewTextHandler(&buf, nil)),
	}

	cli.Errorf("foo %d", 1)
	cli.Errorf("bar")

	assert.Equal(t, []string{"foo 1", "bar"}, cli.recorded())
	assert.Contains(t, buf.String(), "foo 1")
	assert.Contains(t, buf.String(), "bar")
}

func TestRunFailure(t *testing.T) {
	t.Parallel()
	ended := func(err error) *Environment {
		e := &Environment{runDone: make(chan struct{}), runErr: err}
		close(e.runDone)
		return e
	}
	boom := errors.New("boom")

	for _, tc := range []struct {
		name string
		env  *Environment
		want error
	}{
		{name: "still running", env: &Environment{runDone: make(chan struct{}), runErr: boom}},
		{name: "ended without error", env: ended(nil)},
		{name: "ended canceled", env: ended(context.Canceled)},
		{name: "ended wrapping canceled", env: ended(fmt.Errorf("stopping: %w", context.Canceled))},
		{name: "ended with error", env: ended(boom), want: boom},
	} {
		assert.Equal(t, tc.want, tc.env.runFailure(), tc.name)
	}
}

type ctxT struct {
	*testing.T
	ctx context.Context
}

func (t ctxT) Context() context.Context { return t.ctx }

func startEnv(ctx context.Context, t *testing.T, grace time.Duration) *Environment {
	t.Helper()
	cfg := &config.Config{
		HTTPListenAddr: "127.0.0.1:0",
		GRPCListenAddr: "127.0.0.1:0",
		Services:       []string{"storage"},
		StorageConfig: &config.StorageConfig{
			File: &config.StorageConfigFilesystem{Path: "memory://"},
		},
	}
	cfg.Sanitize()
	env := New(t, Config{StartupTimeout: 30 * time.Second, ShutdownTimeout: grace}, cfg)
	env.Start(ctxT{T: t, ctx: ctx})
	require.NoError(t, env.WaitForReady(t.Context()))
	return env
}

func TestStopEnv(t *testing.T) {
	t.Run("well-behaved server", func(t *testing.T) {
		env := startEnv(t.Context(), t, time.Second)

		err := stopEnv(env)

		require.NoError(t, err)
		<-env.runEnded()
	})

	t.Run("signal cancels the server context before shutdown", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		env := startEnv(ctx, t, time.Second)

		cancel()
		<-env.runEnded()
		serverErr := env.runFailure()
		err := stopEnv(env)

		assert.NoError(t, serverErr)
		require.NoError(t, err)
	})

	t.Run("server stop timing out and failing", func(t *testing.T) {
		boom := errors.New("boom")

		timeout := stopFailure(fmt.Errorf("waiting: %w", context.DeadlineExceeded), time.Second)
		failure := stopFailure(boom, time.Second)

		assert.EqualError(t, timeout, "otelfleet did not stop within 1s, abandoning shutdown")
		assert.ErrorIs(t, failure, boom)
		assert.NotContains(t, failure.Error(), "did not stop")
	})
}
