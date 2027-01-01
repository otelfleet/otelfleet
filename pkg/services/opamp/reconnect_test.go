package opamp

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/deployment"
	"github.com/otelfleet/otelfleet/pkg/testutil/storagetestutil"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

func TestReconnectGraceRun(t *testing.T) {
	t.Parallel()
	stale := testStartedAt.Add(-time.Hour)

	t.Run("stale -> disconnected", func(t *testing.T) {
		mgr := newTestManager(t)
		require.NoError(t, mgr.Register(t.Context(), "foo", "foo"))
		require.NoError(t, mgr.Instance("foo").SetConnectionState(t.Context(), connected(stale)))
		synctest.Test(t, func(t *testing.T) {
			done := runGrace(t.Context(), newTestGrace(mgr))
			time.Sleep(testGracePeriod)
			<-done

			state, err := mgr.Instance("foo").GetConnectionState(t.Context())
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.CollectorState_COLLECTOR_STATE_DISCONNECTED, state.GetState())
			assert.True(t, stale.Equal(state.GetDisconnectedAt().AsTime()))
			assert.True(t, stale.Equal(state.GetLastSeen().AsTime()))
		})
	})

	t.Run("connected->disconnected", func(t *testing.T) {
		mgr := newTestManager(t)
		require.NoError(t, mgr.Register(t.Context(), "foo", "foo"))
		require.NoError(t, mgr.Instance("foo").SetConnectionState(t.Context(), connected(stale)))
		synctest.Test(t, func(t *testing.T) {
			done := runGrace(t.Context(), newTestGrace(mgr))
			time.Sleep(testGracePeriod - time.Nanosecond)
			synctest.Wait()
			state, err := mgr.Instance("foo").GetConnectionState(t.Context())
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.CollectorState_COLLECTOR_STATE_CONNECTED, state.GetState())

			time.Sleep(time.Nanosecond)
			<-done
			state, err = mgr.Instance("foo").GetConnectionState(t.Context())
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.CollectorState_COLLECTOR_STATE_DISCONNECTED, state.GetState())
		})
	})

	t.Run("reconnected before grace period", func(t *testing.T) {
		mgr := newTestManager(t)
		require.NoError(t, mgr.Register(t.Context(), "foo", "foo"))
		require.NoError(t, mgr.Instance("foo").SetConnectionState(t.Context(), connected(stale)))
		synctest.Test(t, func(t *testing.T) {
			done := runGrace(t.Context(), newTestGrace(mgr))
			time.Sleep(testGracePeriod / 2)
			require.NoError(t, mgr.Instance("foo").SetConnectionState(t.Context(), connected(testStartedAt)))
			time.Sleep(testGracePeriod / 2)
			<-done

			state, err := mgr.Instance("foo").GetConnectionState(t.Context())
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.CollectorState_COLLECTOR_STATE_CONNECTED, state.GetState())
		})
	})

	t.Run("disconnected->disconnected", func(t *testing.T) {
		mgr := newTestManager(t)
		disconnectedAt := stale.Add(time.Minute)
		require.NoError(t, mgr.Register(t.Context(), "foo", "foo"))
		require.NoError(t, mgr.Instance("foo").SetConnectionState(t.Context(), disconnected(stale, disconnectedAt)))
		synctest.Test(t, func(t *testing.T) {
			done := runGrace(t.Context(), newTestGrace(mgr))
			time.Sleep(testGracePeriod)
			<-done

			state, err := mgr.Instance("foo").GetConnectionState(t.Context())
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.CollectorState_COLLECTOR_STATE_DISCONNECTED, state.GetState())
			assert.True(t, disconnectedAt.Equal(state.GetDisconnectedAt().AsTime()))
		})
	})

	t.Run("no connection", func(t *testing.T) {
		mgr := newTestManager(t)
		require.NoError(t, mgr.Register(t.Context(), "foo", "foo"))
		require.NoError(t, mgr.Register(t.Context(), "bar", "bar"))
		require.NoError(t, mgr.Instance("bar").SetConnectionState(t.Context(), connected(stale)))
		synctest.Test(t, func(t *testing.T) {
			done := runGrace(t.Context(), newTestGrace(mgr))
			time.Sleep(testGracePeriod)
			<-done

			state, err := mgr.Instance("bar").GetConnectionState(t.Context())
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.CollectorState_COLLECTOR_STATE_DISCONNECTED, state.GetState())
			_, err = mgr.Instance("foo").GetConnectionState(t.Context())
			assert.True(t, grpcutil.IsErrorNotFound(err))
		})
	})

	t.Run("cancellable", func(t *testing.T) {
		mgr := newTestManager(t)
		require.NoError(t, mgr.Register(t.Context(), "foo", "foo"))
		require.NoError(t, mgr.Instance("foo").SetConnectionState(t.Context(), connected(stale)))
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			done := runGrace(ctx, newTestGrace(mgr))
			time.Sleep(testGracePeriod / 2)
			cancel()
			<-done

			state, err := mgr.Instance("foo").GetConnectionState(t.Context())
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.CollectorState_COLLECTOR_STATE_CONNECTED, state.GetState())
		})
	})
}

const testGracePeriod = 30 * time.Second

var testStartedAt = time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)

func newTestManager(t *testing.T) deployment.Manager {
	t.Helper()
	return deployment.NewManager(storagetestutil.NewTypeURLStore(t, "test"))
}

func newTestGrace(mgr deployment.Manager) *reconnectGrace {
	return &reconnectGrace{
		mgr:    mgr,
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		period: testGracePeriod,
	}
}

func disconnected(lastSeen, disconnectedAt time.Time) *v1alpha1.ConnectionStatus {
	return &v1alpha1.ConnectionStatus{
		State:          v1alpha1.CollectorState_COLLECTOR_STATE_DISCONNECTED,
		LastSeen:       timestamppb.New(lastSeen),
		DisconnectedAt: timestamppb.New(disconnectedAt),
	}
}

func runGrace(ctx context.Context, r *reconnectGrace) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Run(ctx, testStartedAt)
	}()
	return done
}
