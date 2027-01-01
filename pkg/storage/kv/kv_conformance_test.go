package kv_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
	"github.com/otelfleet/otelfleet/pkg/testutil"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

func TestBaseKV(t *testing.T) {
	t.Parallel()
	for name, factory := range brokerFactories() {
		t.Run(name, func(t *testing.T) {
			testBaseKVConformance(t, func(t *testing.T) kv.BaseKV {
				return factory(t).broker.KeyValue("test")
			})
		})
	}
}

func testBaseKVConformance(t *testing.T, storeF func(t *testing.T) kv.BaseKV) {
	t.Helper()
	t.Run("Put", func(t *testing.T) { testPut(t, storeF(t)) })
	t.Run("Get", func(t *testing.T) { testGet(t, storeF(t)) })
	t.Run("GetLatest", func(t *testing.T) { testGetLatest(t, storeF(t)) })
	t.Run("Delete", func(t *testing.T) { testDelete(t, storeF(t)) })
	t.Run("ListBoundaries", func(t *testing.T) { testListBoundaries(t, storeF(t)) })
	t.Run("List", func(t *testing.T) { testList(t, storeF(t)) })
	t.Run("Watch", func(t *testing.T) { testWatch(t, storeF) })
}

func testPut(t *testing.T, store kv.BaseKV) {
	for name, tc := range map[string]struct {
		key   string
		value []byte
	}{
		"simple":       {key: "a", value: []byte("1")},
		"nested key":   {key: "a/b/c", value: []byte("2")},
		"empty value":  {key: "empty", value: []byte{}},
		"binary value": {key: "bin", value: []byte{0x00, 0xff, 0x10}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			require.NoError(t, store.Put(ctx, tc.key, tc.value))
			got, err := store.Get(ctx, tc.key)
			require.NoError(t, err)
			assert.Equal(t, tc.value, got)
		})
	}

	t.Run("overwrites", func(t *testing.T) {
		ctx := t.Context()
		require.NoError(t, store.Put(t.Context(), "k", []byte("v1")))
		require.NoError(t, store.Put(t.Context(), "k", []byte("v2")))
		got, err := store.Get(ctx, "k")
		require.NoError(t, err)
		assert.Equal(t, "v2", string(got))
	})

	t.Run("many put", func(t *testing.T) {
		for i := range 1000 {
			require.NoError(t, store.Put(t.Context(), fmt.Sprintf("k-%d", i), []byte(fmt.Sprintf("v-%d", i))))
		}
	})
}

func testGet(t *testing.T, store kv.BaseKV) {
	require.NoError(t, store.Put(t.Context(), "a", []byte("1")))
	require.NoError(t, store.Put(t.Context(), "p/b", []byte("2")))

	for name, tc := range map[string]struct {
		key  string
		want string
	}{
		"top level": {key: "a", want: "1"},
		"nested":    {key: "p/b", want: "2"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := store.Get(t.Context(), tc.key)
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
		})
	}

	for name, key := range map[string]string{
		"missing key":        "nope",
		"prefix of a key":    "p",
		"exact prefix match": "p/",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := store.Get(t.Context(), key)
			require.Error(t, err)
			assert.True(t, grpcutil.IsErrorNotFound(err), "expected NotFound, got %v", err)
		})
	}
}

func testGetLatest(t *testing.T, store kv.BaseKV) {
	require.NoError(t, store.Put(t.Context(), "p/1", []byte("first")))
	require.NoError(t, store.Put(t.Context(), "p/3", []byte("last")))
	require.NoError(t, store.Put(t.Context(), "p/2", []byte("middle")))
	require.NoError(t, store.Put(t.Context(), "q/9", []byte("other")))

	for name, tc := range map[string]struct {
		prefix string
		want   string
	}{
		"lexicographically last under prefix": {prefix: "p", want: "last"},
		"single entry":                        {prefix: "q", want: "other"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := store.GetLatest(t.Context(), tc.prefix)
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
		})
	}

	t.Run("no entries under prefix", func(t *testing.T) {
		_, err := store.GetLatest(t.Context(), "zz")
		require.Error(t, err)
		assert.True(t, grpcutil.IsErrorNotFound(err), "expected NotFound, got %v", err)
	})
}

func testDelete(t *testing.T, store kv.BaseKV) {
	ctx := t.Context()
	require.NoError(t, store.Put(t.Context(), "k", []byte("v")))
	require.NoError(t, store.Put(t.Context(), "k/child", []byte("c")))

	require.NoError(t, store.Delete(ctx, "k"))

	t.Run("key is gone", func(t *testing.T) {
		_, err := store.Get(ctx, "k")
		require.Error(t, err)
		assert.True(t, grpcutil.IsErrorNotFound(err), "expected NotFound, got %v", err)
	})

	t.Run("leaves other keys", func(t *testing.T) {
		got, err := store.Get(ctx, "k/child")
		require.NoError(t, err)
		assert.Equal(t, "c", string(got))
	})

	t.Run("is idempotent", func(t *testing.T) {
		assert.NoError(t, store.Delete(ctx, "k"))
	})
}

func testList(t *testing.T, store kv.BaseKV) {
	require.NoError(t, store.Put(t.Context(), "p/b", []byte("2")))
	require.NoError(t, store.Put(t.Context(), "p/a", []byte("1")))
	require.NoError(t, store.Put(t.Context(), "p/c/d", []byte("3")))
	require.NoError(t, store.Put(t.Context(), "q/a", []byte("4")))

	for name, tc := range map[string]struct {
		prefix string
		want   []kv.Entry
	}{
		"whole store": {prefix: "", want: []kv.Entry{
			{Key: "p/a", Value: []byte("1")},
			{Key: "p/b", Value: []byte("2")},
			{Key: "p/c/d", Value: []byte("3")},
			{Key: "q/a", Value: []byte("4")},
		}},
		"subtree": {prefix: "p", want: []kv.Entry{
			{Key: "a", Value: []byte("1")},
			{Key: "b", Value: []byte("2")},
			{Key: "c/d", Value: []byte("3")},
		}},
		"nested subtree": {prefix: "p/c", want: []kv.Entry{
			{Key: "d", Value: []byte("3")},
		}},
		"prefix with no entries": {prefix: "zz", want: []kv.Entry{}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			entries, err := store.ListEntries(ctx, tc.prefix)
			require.NoError(t, err)
			assert.Equal(t, tc.want, entries, "entries must be sorted and prefix-relative")

			keys, err := store.ListKeys(ctx, tc.prefix)
			require.NoError(t, err)
			assert.Equal(t, entryKeys(tc.want), keys)

			values, err := store.List(ctx, tc.prefix)
			require.NoError(t, err)
			assert.Equal(t, entryValues(tc.want), values)
		})
	}
}

func entryKeys(entries []kv.Entry) []string {
	keys := make([]string, len(entries))
	for i, e := range entries {
		keys[i] = e.Key
	}
	return keys
}

func entryValues(entries []kv.Entry) [][]byte {
	values := make([][]byte, len(entries))
	for i, e := range entries {
		values[i] = e.Value
	}
	return values
}

func testWatch(t *testing.T, storeF func(t *testing.T) kv.BaseKV) {
	t.Run("put", func(t *testing.T) {
		store := storeF(t)
		events, err := store.Watch(t.Context(), "")
		require.NoError(t, err)

		require.NoError(t, store.Put(t.Context(), "k", []byte("v")))
		assert.Equal(t, kv.WatchEvent{Key: "k"}, testutil.Receive(t, events, watchTimeout))
	})

	t.Run("delete", func(t *testing.T) {
		store := storeF(t)
		events, err := store.Watch(t.Context(), "")
		require.NoError(t, err)

		require.NoError(t, store.Put(t.Context(), "d", []byte("v")))
		require.Equal(t, kv.WatchEvent{Key: "d"}, testutil.Receive(t, events, watchTimeout))

		require.NoError(t, store.Delete(t.Context(), "d"))
		assert.Equal(t, kv.WatchEvent{Key: "d", Deleted: true}, testutil.Receive(t, events, watchTimeout))
	})

	t.Run("closes on context cancellation", func(t *testing.T) {
		ctx, ca := context.WithCancel(t.Context())
		events, err := storeF(t).Watch(ctx, "")
		require.NoError(t, err)
		ca()

		select {
		case <-events:
		case <-time.After(watchTimeout):
			assert.Fail(t, "watch channel not closed after context cancellation")
		}
	})
}

func testListBoundaries(t *testing.T, store kv.BaseKV) {
	require.NoError(t, store.Put(t.Context(), "p", []byte("point")))
	require.NoError(t, store.Put(t.Context(), "p/a", []byte("first")))
	require.NoError(t, store.Put(t.Context(), "p/z", []byte("last")))
	require.NoError(t, store.Put(t.Context(), "p0/a", []byte("neighbor")))
	keys, err := store.ListKeys(t.Context(), "p")
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "z"}, keys)
	latest, err := store.GetLatest(t.Context(), "p")
	require.NoError(t, err)
	assert.Equal(t, []byte("last"), latest)
	_, err = store.GetLatest(t.Context(), "p/a")
	require.Error(t, err)
	assert.True(t, grpcutil.IsErrorNotFound(err), "expected NotFound, got %v", err)
}
