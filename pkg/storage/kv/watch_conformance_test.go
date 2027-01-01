package kv_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
	"github.com/otelfleet/otelfleet/pkg/testutil"
)

func TestWatch(t *testing.T) {
	t.Parallel()
	for name, factory := range brokerFactories() {
		t.Run(name, func(t *testing.T) {
			t.Run("scopes", func(t *testing.T) { testWatchScopes(t, factory) })
			t.Run("backpressure", func(t *testing.T) { testWatchBackpressure(t, factory) })
			t.Run("concurrent writers", func(t *testing.T) { testWatchConcurrentWriters(t, factory) })
			t.Run("shutdown", func(t *testing.T) { testWatchShutdown(t, factory) })
			t.Run("subscription boundary after reopen", func(t *testing.T) {
				fixture := factory(t)
				require.NoError(t, fixture.broker.KeyValue("test").Put(t.Context(), "a", []byte("value")))
				require.NoError(t, fixture.close())
				store := fixture.reopen().KeyValue("test")
				value, err := store.Get(t.Context(), "a")
				require.NoError(t, err)
				assert.Equal(t, []byte("value"), value)
				events, err := store.Watch(t.Context(), "")
				require.NoError(t, err)
				require.NoError(t, store.Put(t.Context(), "b", []byte("value")))
				assert.Equal(t, kv.WatchEvent{Key: "b"}, testutil.Receive(t, events, watchTimeout))
			})
		})
	}
}

func testWatchScopes(t *testing.T, factory func(*testing.T) brokerFixture) {
	broker := factory(t).broker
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
	assert.Equal(t, []kv.WatchEvent{
		{Key: "p"},
		{Key: "p/a"},
		{
			Key:     "p/a",
			Deleted: true,
		},
		{Key: "p/end"},
	}, testutil.ReceiveN(t, events, 4, watchTimeout))
}

func testWatchBackpressure(t *testing.T, factory func(*testing.T) brokerFixture) {
	store := factory(t).broker.KeyValue("test")
	events, err := store.Watch(t.Context(), "")
	require.NoError(t, err)
	expected := numberedEvents(64)
	requireWritesComplete(t, store, expected)
	assert.Equal(t, expected, testutil.ReceiveN(t, events, len(expected), watchTimeout))
}

func testWatchConcurrentWriters(t *testing.T, factory func(*testing.T) brokerFixture) {
	broker := factory(t).broker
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
		require.NoError(t, testutil.Receive(t, done, watchTimeout))
	}
	actual := testutil.ReceiveN(t, first, len(expected), watchTimeout)
	assert.ElementsMatch(t, expected, actual)
	assert.Equal(t, actual, testutil.ReceiveN(t, second, len(expected), watchTimeout))
}

func testWatchShutdown(t *testing.T, factory func(*testing.T) brokerFixture) {
	for _, shutdown := range []string{"context", "database"} {
		t.Run(shutdown, func(t *testing.T) {
			fixture := factory(t)
			store := fixture.broker.KeyValue("test")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			events, err := store.Watch(ctx, "")
			require.NoError(t, err)
			requireWritesComplete(t, store, numberedEvents(64))
			if shutdown == "context" {
				cancel()
			} else {
				done := make(chan error, 1)
				go func() { done <- fixture.close() }()
				require.NoError(t, testutil.Receive(t, done, watchTimeout))
			}
			testutil.ReceiveUntilClosed(t, events, watchTimeout)
			if shutdown == "context" {
				require.NoError(t, fixture.close())
			}
		})
	}
}
