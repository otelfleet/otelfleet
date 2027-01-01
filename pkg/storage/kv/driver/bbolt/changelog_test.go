package bbolt

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
)

func TestChangelog(t *testing.T) {
	t.Run("sequence and records survive reopen", func(t *testing.T) {
		path := t.TempDir()
		db, err := Open(path)
		require.NoError(t, err)
		store := &prefixedKV{db: db, prefix: "test"}
		require.NoError(t, db.db.Update(func(tx *bolt.Tx) error {
			return store.appendChange(tx, opModify, "a")
		}))
		require.NoError(t, db.Close())
		db = openTestDB(t, path)
		store = &prefixedKV{db: db, prefix: "test"}
		version, err := store.currentVersion()
		require.NoError(t, err)
		assert.Equal(t, uint64(1), version)
		require.NoError(t, db.db.Update(func(tx *bolt.Tx) error {
			return store.appendChange(tx, opDelete, "b")
		}))
		records, err := store.changesSince(t.Context(), 0)
		require.NoError(t, err)
		assert.Equal(t, []change{
			{
				version: 1,
				event:   kv.WatchEvent{Key: "a"},
			},
			{
				version: 2,
				event: kv.WatchEvent{
					Key:     "b",
					Deleted: true,
				},
			},
		}, records)
	})
	t.Run("versions follow serialized write transactions", func(t *testing.T) {
		db := openTestDB(t, t.TempDir())
		store := &prefixedKV{db: db, prefix: "test"}
		barrier := make(chan struct{})
		done := make(chan error, 4)
		committed := make([]kv.WatchEvent, 0, 64)
		for writer := range 4 {
			go func() {
				<-barrier
				for i := range 16 {
					key := fmt.Sprintf("%d/%d", writer, i)
					if err := db.db.Update(func(tx *bolt.Tx) error {
						if err := store.appendChange(tx, opModify, key); err != nil {
							return err
						}
						committed = append(committed, kv.WatchEvent{Key: key})
						return nil
					}); err != nil {
						done <- err
						return
					}
				}
				done <- nil
			}()
		}
		close(barrier)
		for range 4 {
			select {
			case err := <-done:
				require.NoError(t, err)
			case <-time.After(watchTimeout):
				require.FailNow(t, "write transaction timeout")
			}
		}
		records, err := store.changesSince(t.Context(), 0)
		require.NoError(t, err)
		require.Len(t, records, len(committed))
		for i, record := range records {
			assert.Equal(t, uint64(i+1), record.version)
			assert.Equal(t, committed[i], record.event)
		}
	})
}
