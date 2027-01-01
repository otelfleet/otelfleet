package bbolt

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
		require.NoError(t, NewKVBroker(db).KeyValue("").Put(t.Context(), "key", []byte("value")))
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
		require.NoError(t, NewKVBroker(first).KeyValue("").Put(t.Context(), "key", []byte("value")))
		second := openTestDB(t, "memory://")
		keys, err := NewKVBroker(second).KeyValue("").ListKeys(t.Context(), "")
		require.NoError(t, err)
		assert.Empty(t, keys)
		require.NoError(t, first.Close())
		_, err = os.Stat(path)
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}
