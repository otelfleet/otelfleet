package bbolt

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"
)

const watchTimeout = 5 * time.Second

func openTestDB(t *testing.T, path string) *DB {
	t.Helper()
	db, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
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
