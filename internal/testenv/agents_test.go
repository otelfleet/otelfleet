package testenv

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/internal/testenv/tui"
	"github.com/otelfleet/otelfleet/pkg/config"
)

const (
	agentWaitFor = 10 * time.Second
	agentTick    = 20 * time.Millisecond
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

func startOpAMPEnv(t *testing.T) *Environment {
	t.Helper()
	cfg := &config.Config{
		HTTPListenAddr: "127.0.0.1:0",
		GRPCListenAddr: "127.0.0.1:0",
		Services:       []string{"gateway"},
		StorageConfig: &config.StorageConfig{
			File: &config.StorageConfigFilesystem{Path: "memory://"},
		},
		OpAMP: &config.OpAMPConfig{ListenAddr: "127.0.0.1:0"},
	}
	cfg.Sanitize()
	env := New(t, NewDefaultConfig(), cfg)
	env.Start(ctxT{T: t, ctx: t.Context()})
	require.NoError(t, env.WaitForReady(t.Context()))
	t.Cleanup(func() {
		assert.NoError(t, env.Stop(context.Background()))
	})
	return env
}

func TestAgentPool(t *testing.T) {
	t.Run("added agents connect", func(t *testing.T) {
		env := startOpAMPEnv(t)
		logs := &syncBuffer{}
		pool := newAgentPool(t.Context(), env.OpAMPURL(), slog.New(slog.NewTextHandler(logs, nil)))

		require.NoError(t, pool.Add(t.Context(), env.CreateBootstrapToken))
		require.NoError(t, pool.Add(t.Context(), env.CreateBootstrapToken))

		require.EventuallyWithT(t, func(c *assert.CollectT) {
			connected, requested := pool.Count()
			assert.Equal(c, 2, connected)
			assert.Equal(c, 2, requested)
		}, agentWaitFor, agentTick)
		select {
		case <-pool.Changed():
		default:
			assert.Fail(t, "no change was signalled")
		}
		assert.Contains(t, logs.String(), "instance_uid=")
		assert.NoError(t, pool.stop(t.Context()))
	})

	t.Run("unreachable server keeps the agent requested", func(t *testing.T) {
		logs := &syncBuffer{}
		pool := newAgentPool(t.Context(), "ws://127.0.0.1:1/v1/opamp", slog.New(slog.NewTextHandler(logs, nil)))

		require.NoError(t, pool.Add(t.Context(), staticToken("")))

		require.EventuallyWithT(t, func(c *assert.CollectT) {
			assert.Contains(c, logs.String(), "agent connect failed")
		}, agentWaitFor, agentTick)
		connected, requested := pool.Count()
		assert.Equal(t, 0, connected)
		assert.Equal(t, 1, requested)
		assert.NoError(t, pool.stop(t.Context()))
	})

	t.Run("add after stop fails", func(t *testing.T) {
		env := startOpAMPEnv(t)
		pool := newAgentPool(t.Context(), env.OpAMPURL(), slog.New(slog.NewTextHandler(&syncBuffer{}, nil)))
		require.NoError(t, pool.Add(t.Context(), env.CreateBootstrapToken))
		require.NoError(t, pool.stop(t.Context()))
		_, requestedBefore := pool.Count()

		assert.Error(t, pool.Add(t.Context(), env.CreateBootstrapToken))

		_, requested := pool.Count()
		assert.Equal(t, requestedBefore, requested)
	})

	t.Run("adds racing stop are all stopped", func(t *testing.T) {
		env := startOpAMPEnv(t)
		pool := newAgentPool(t.Context(), env.OpAMPURL(), slog.New(slog.NewTextHandler(&syncBuffer{}, nil)))
		const adds = 20
		errs := make([]error, adds)
		var wg sync.WaitGroup
		for i := range adds {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[i] = pool.Add(t.Context(), env.CreateBootstrapToken)
			}()
		}
		assert.NoError(t, pool.stop(t.Context()))
		wg.Wait()

		started := 0
		for _, err := range errs {
			if err == nil {
				started++
			}
		}
		_, requested := pool.Count()
		assert.Equal(t, started, requested)
		assert.Error(t, pool.Add(t.Context(), env.CreateBootstrapToken))
	})

	t.Run("token creation failure starts no agent", func(t *testing.T) {
		pool := newAgentPool(t.Context(), "ws://127.0.0.1:1/v1/opamp", slog.New(slog.NewTextHandler(&syncBuffer{}, nil)))
		createErr := errors.New("token service unavailable")

		err := pool.Add(t.Context(), func(context.Context) (string, error) { return "", createErr })

		assert.ErrorIs(t, err, createErr)
		_, requested := pool.Count()
		assert.Equal(t, 0, requested)
		assert.NoError(t, pool.stop(t.Context()))
	})

	t.Run("agents with rejected tokens stay disconnected", func(t *testing.T) {
		env := startOpAMPEnv(t)
		logs := &syncBuffer{}
		pool := newAgentPool(t.Context(), env.OpAMPURL(), slog.New(slog.NewTextHandler(logs, nil)))

		require.NoError(t, pool.Add(t.Context(), env.CreateBootstrapToken))
		require.NoError(t, pool.Add(t.Context(), staticToken("not-a-token")))

		require.EventuallyWithT(t, func(c *assert.CollectT) {
			connected, requested := pool.Count()
			assert.Equal(c, 1, connected)
			assert.Equal(c, 2, requested)
			assert.Contains(c, logs.String(), "agent connect failed")
		}, agentWaitFor, agentTick)
		assert.NoError(t, pool.stop(t.Context()))
	})
}

func staticToken(token string) tui.CreateTokenFunc {
	return func(context.Context) (string, error) { return token, nil }
}
