package bbolt

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
	"github.com/otelfleet/otelfleet/pkg/testutil"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

func TestKeySize(t *testing.T) {
	db := openTestDB(t, t.TempDir())
	store := NewKVBroker(db).KeyValue("test")
	events, err := store.Watch(t.Context(), "")
	require.NoError(t, err)
	key := strings.Repeat("k", bolt.MaxKeySize-len("test/"))
	require.NoError(t, store.Put(t.Context(), key, []byte("value")))
	assert.Equal(t, kv.WatchEvent{Key: key}, testutil.Receive(t, events, watchTimeout))
	require.ErrorIs(t, store.Put(t.Context(), key+"k", []byte("rejected")), bolt.ErrKeyTooLarge)
	_, err = store.Get(t.Context(), key+"k")
	assert.True(t, grpcutil.IsErrorNotFound(err))
	require.NoError(t, store.Put(t.Context(), "sentinel", []byte("value")))
	assert.Equal(t, kv.WatchEvent{Key: "sentinel"}, testutil.Receive(t, events, watchTimeout))
	assert.Equal(t, 2, countChangeRecords(t, db))
}
