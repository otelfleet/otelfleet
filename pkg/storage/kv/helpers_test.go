package kv_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
	otelbbolt "github.com/otelfleet/otelfleet/pkg/storage/kv/driver/bbolt"
	"github.com/otelfleet/otelfleet/pkg/testutil"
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

const watchTimeout = 5 * time.Second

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

func requireWritesComplete(t *testing.T, store kv.BaseKV, events []kv.WatchEvent) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- writeEvents(t.Context(), store, events) }()
	require.NoError(t, testutil.Receive(t, done, watchTimeout))
}
