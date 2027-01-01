package bbolt

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
)

func TestChangelogIsNotVisible(t *testing.T) {
	store := NewKVBroker(openTestDB(t, t.TempDir())).KeyValue("test")
	require.NoError(t, store.Put(t.Context(), "a/b", []byte("value")))
	require.NoError(t, store.Delete(t.Context(), "a/b"))
	keys, err := store.ListKeys(t.Context(), "")
	require.NoError(t, err)
	assert.Empty(t, keys)
	entries, err := store.ListEntries(t.Context(), "")
	require.NoError(t, err)
	assert.Empty(t, entries)
	_, err = store.Get(t.Context(), "\x00change/test/")
	assert.Error(t, err)
}

func TestChangelogVersionSurvivesReopen(t *testing.T) {
	path := t.TempDir()
	db, err := Open(path)
	require.NoError(t, err)
	store := NewKVBroker(db).KeyValue("test")
	require.NoError(t, store.Put(t.Context(), "a", []byte("value")))
	require.NoError(t, db.Close())
	db = openTestDB(t, path)
	store = NewKVBroker(db).KeyValue("test")
	value, err := store.Get(t.Context(), "a")
	require.NoError(t, err)
	assert.Equal(t, []byte("value"), value)
	events, err := store.Watch(t.Context(), "")
	require.NoError(t, err)
	require.NoError(t, store.Put(t.Context(), "b", []byte("value")))
	assert.Equal(t, kv.WatchEvent{Key: "b"}, recvEvent(t, events))
	assert.Equal(t, 2, countChangeRecords(t, db))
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

func TestWatchScopes(t *testing.T) {
	broker := NewKVBroker(openTestDB(t, t.TempDir()))
	first, second := broker.KeyValue("test"), broker.KeyValue("test")
	nested := broker.KeyValue("test/nested")
	events, err := first.Watch(t.Context(), "p")
	require.NoError(t, err)
	require.NoError(t, nested.Put(t.Context(), "p/a", []byte("other scope")))
	require.NoError(t, second.Put(t.Context(), "p0/a", []byte("neighbor")))
	require.NoError(t, second.Put(t.Context(), "p", []byte("exact")))
	require.NoError(t, second.Put(t.Context(), "p/a", []byte("child")))
	require.NoError(t, second.Delete(t.Context(), "p/a"))
	require.NoError(t, second.Put(t.Context(), "p/end", []byte("sentinel")))
	assert.Equal(t, []kv.WatchEvent{{Key: "p"}, {Key: "p/a"}, {Key: "p/a", Deleted: true}, {Key: "p/end"}}, receiveEvents(t, events, 4))
}

func TestWatchBackpressure(t *testing.T) {
	store := NewKVBroker(openTestDB(t, t.TempDir())).KeyValue("test")
	events, err := store.Watch(t.Context(), "")
	require.NoError(t, err)
	expected := numberedEvents(64)
	requireWritesComplete(t, store, expected)
	assert.Equal(t, expected, receiveEvents(t, events, len(expected)))
}

func TestWatchConcurrentWriters(t *testing.T) {
	db := openTestDB(t, t.TempDir())
	broker := NewKVBroker(db)
	first, err := broker.KeyValue("test").Watch(t.Context(), "")
	require.NoError(t, err)
	second, err := broker.KeyValue("test").Watch(t.Context(), "")
	require.NoError(t, err)
	expected := numberedEvents(64)
	barrier := make(chan struct{})
	done := make(chan error, 4)
	for i := range 4 {
		store := broker.KeyValue("test")
		go func() { <-barrier; done <- writeEvents(t.Context(), store, expected[i*16:(i+1)*16]) }()
	}
	close(barrier)
	for range 4 {
		requireCompleted(t, done)
	}
	actual := receiveEvents(t, first, len(expected))
	assert.ElementsMatch(t, expected, actual)
	assert.Equal(t, actual, receiveEvents(t, second, len(expected)))
	records, err := broker.KeyValue("test").(*prefixedKV).changesSince(t.Context(), 0)
	require.NoError(t, err)
	persisted := make([]kv.WatchEvent, len(records))
	for i, record := range records {
		persisted[i] = record.event
	}
	assert.Equal(t, persisted, actual)
}

func TestWatchShutdown(t *testing.T) {
	for _, shutdown := range []string{"context", "database"} {
		t.Run(shutdown, func(t *testing.T) {
			db, err := Open(t.TempDir())
			require.NoError(t, err)
			store := NewKVBroker(db).KeyValue("test")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			events, err := store.Watch(ctx, "")
			require.NoError(t, err)
			requireWritesComplete(t, store, numberedEvents(64))
			if shutdown == "context" {
				cancel()
			} else {
				done := make(chan error, 1)
				go func() { done <- db.Close() }()
				requireCompleted(t, done)
			}
			receiveUntilClosed(t, events)
			if shutdown == "context" {
				require.NoError(t, db.Close())
			}
		})
	}
}
