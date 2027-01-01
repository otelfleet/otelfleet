package bbolt

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
)

const watchTimeout = 5 * time.Second

func openTestDB(t *testing.T, path string) *DB {
	t.Helper()
	db, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

func recvEvent(t *testing.T, events <-chan kv.WatchEvent) kv.WatchEvent {
	t.Helper()
	select {
	case event, ok := <-events:
		require.True(t, ok, "watch closed early")
		return event
	case <-time.After(watchTimeout):
		require.FailNow(t, "watch event timeout")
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

func countChangeRecords(t *testing.T, db *DB) int {
	t.Helper()
	count := 0
	require.NoError(t, db.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("changes")).ForEachBucket(func(key []byte) error {
			return tx.Bucket([]byte("changes")).Bucket(key).ForEach(func(_, _ []byte) error { count++; return nil })
		})
	}))
	return count
}
