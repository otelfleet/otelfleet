package kv_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
	otelbbolt "github.com/otelfleet/otelfleet/pkg/storage/kv/driver/bbolt"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

type brokerFixture struct {
	broker kv.Broker
	close  func() error
	reopen func() kv.Broker
}

func brokerFactories() map[string]func(*testing.T) brokerFixture {
	return map[string]func(*testing.T) brokerFixture{
		"bbolt": func(t *testing.T) brokerFixture {
			path := t.TempDir()
			var db *otelbbolt.DB
			open := func() kv.Broker {
				var err error
				db, err = otelbbolt.Open(path)
				require.NoError(t, err)
				return otelbbolt.NewKVBroker(db)
			}
			closeDB := func() error {
				err := db.Close()
				db = nil
				return err
			}
			t.Cleanup(func() {
				if db != nil {
					require.NoError(t, closeDB())
				}
			})
			return brokerFixture{broker: open(), close: closeDB, reopen: open}
		},
	}
}

func put(t *testing.T, store kv.BaseKV, key, value string) {
	t.Helper()
	require.NoError(t, store.Put(t.Context(), key, []byte(value)))
}

func putAll(t *testing.T, store kv.BaseKV, entries map[string]string) {
	t.Helper()
	for k, v := range entries {
		put(t, store, k, v)
	}
}

func assertNotFound(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	assert.True(t, grpcutil.IsErrorNotFound(err), "expected NotFound, got %v", err)
}

const watchTimeout = 5 * time.Second

func recvEvent(t *testing.T, events <-chan kv.WatchEvent) kv.WatchEvent {
	t.Helper()
	select {
	case evt, ok := <-events:
		require.True(t, ok, "watch channel closed early")
		return evt
	case <-time.After(watchTimeout):
		require.Fail(t, "timed out waiting for watch event")
		return kv.WatchEvent{}
	}
}

func receiveEvents(t *testing.T, events <-chan kv.WatchEvent, n int) []kv.WatchEvent {
	t.Helper()
	result := make([]kv.WatchEvent, n)
	for i := range result {
		result[i] = recvEvent(t, events)
	}
	return result
}

func numberedEvents(n int) []kv.WatchEvent {
	result := make([]kv.WatchEvent, n)
	for i := range result {
		result[i] = kv.WatchEvent{Key: fmt.Sprintf("k/%03d", i)}
	}
	return result
}

func writeEvents(ctx context.Context, store kv.BaseKV, events []kv.WatchEvent) error {
	for _, event := range events {
		if err := store.Put(ctx, event.Key, []byte("value")); err != nil {
			return err
		}
	}
	return nil
}

func requireCompleted(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(watchTimeout):
		require.FailNow(t, "operation timeout")
	}
}

func requireWritesComplete(t *testing.T, store kv.BaseKV, events []kv.WatchEvent) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- writeEvents(t.Context(), store, events) }()
	requireCompleted(t, done)
}

func receiveUntilClosed(t *testing.T, events <-chan kv.WatchEvent) {
	t.Helper()
	deadline := time.After(watchTimeout)
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return
			}
		case <-deadline:
			require.FailNow(t, "watch closure timeout")
		}
	}
}
