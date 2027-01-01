package bbolt

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"
)

func TestOpen(t *testing.T) {
	t.Run("fresh directory", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "storage")
		db := openTestDB(t, path)
		dir, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), dir.Mode().Perm())
		file, err := os.Stat(filepath.Join(path, "store.db"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), file.Mode().Perm())
		require.NoError(t, db.db.View(func(tx *bolt.Tx) error {
			assert.NotNil(t, tx.Bucket([]byte("data")))
			assert.NotNil(t, tx.Bucket([]byte("changes")))
			return nil
		}))
	})
	t.Run("legacy directory", func(t *testing.T) {
		path := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(path, "CURRENT"), []byte("legacy"), 0o600))
		_, err := Open(path)
		require.ErrorContains(t, err, "configure a fresh storage directory")
		content, err := os.ReadFile(filepath.Join(path, "CURRENT"))
		require.NoError(t, err)
		assert.Equal(t, []byte("legacy"), content)
		_, err = os.Stat(filepath.Join(path, "store.db"))
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
	t.Run("ephemeral", func(t *testing.T) {
		first, err := Open("memory://")
		require.NoError(t, err)
		path := first.tempDir
		require.NoError(t, first.db.Update(func(tx *bolt.Tx) error {
			return tx.Bucket([]byte("data")).Put([]byte("key"), []byte("value"))
		}))
		second := openTestDB(t, "memory://")
		require.NoError(t, second.db.View(func(tx *bolt.Tx) error {
			assert.Zero(t, tx.Bucket([]byte("data")).Stats().KeyN)
			return nil
		}))
		require.NoError(t, first.Close())
		_, err = os.Stat(path)
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}
