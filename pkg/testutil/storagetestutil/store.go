package storagetestutil

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/storage/kv/driver/bbolt"
	"github.com/otelfleet/otelfleet/pkg/storage/object/driver/basekv"
)

// NewTypeURLStore opens a temporary bbolt-backed object store.
func NewTypeURLStore(t *testing.T, bucket string) *basekv.StorageProtoObject {
	t.Helper()
	db, err := bbolt.Open(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return basekv.NewTypeURLStore(bbolt.NewKVBroker(db).KeyValue(bucket))
}
