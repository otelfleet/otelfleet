package bbolt

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

func TestNestedBrokerData(t *testing.T) {
	broker := NewKVBroker(openTestDB(t, t.TempDir()))
	outer, inner := broker.KeyValue("a"), broker.KeyValue("a/b")
	require.NoError(t, inner.Put(t.Context(), "k", []byte("value")))
	got, err := outer.Get(t.Context(), "b/k")
	require.NoError(t, err)
	assert.Equal(t, []byte("value"), got)
}

func TestKeySize(t *testing.T) {
	db := openTestDB(t, t.TempDir())
	store := NewKVBroker(db).KeyValue("test")
	events, err := store.Watch(t.Context(), "")
	require.NoError(t, err)
	key := strings.Repeat("k", bolt.MaxKeySize-len("test/"))
	require.NoError(t, store.Put(t.Context(), key, []byte("value")))
	assert.Equal(t, kv.WatchEvent{Key: key}, recvEvent(t, events))
	require.ErrorIs(t, store.Put(t.Context(), key+"k", []byte("rejected")), bolt.ErrKeyTooLarge)
	_, err = store.Get(t.Context(), key+"k")
	assert.True(t, grpcutil.IsErrorNotFound(err))
	require.NoError(t, store.Put(t.Context(), "sentinel", []byte("value")))
	assert.Equal(t, kv.WatchEvent{Key: "sentinel"}, recvEvent(t, events))
	assert.Equal(t, 2, countChangeRecords(t, db))
}
