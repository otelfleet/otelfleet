package kv_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
)

func TestBroker(t *testing.T) {
	t.Parallel()
	for name, factory := range brokerFactories() {
		t.Run(name, func(t *testing.T) {
			t.Run("nested data", func(t *testing.T) {
				broker := factory(t).broker
				outer, inner := broker.KeyValue("a"), broker.KeyValue("a/b")
				require.NoError(t, inner.Put(t.Context(), "k", []byte("value")))
				got, err := outer.Get(t.Context(), "b/k")
				require.NoError(t, err)
				assert.Equal(t, []byte("value"), got)
			})
			t.Run("changes stay outside data", func(t *testing.T) {
				store := factory(t).broker.KeyValue("test")
				require.NoError(t, store.Put(t.Context(), "a/b", []byte("value")))
				require.NoError(t, store.Delete(t.Context(), "a/b"))
				require.NoError(t, store.Put(t.Context(), "c", []byte("remaining")))
				keys, err := store.ListKeys(t.Context(), "")
				require.NoError(t, err)
				assert.Equal(t, []string{"c"}, keys)
				entries, err := store.ListEntries(t.Context(), "")
				require.NoError(t, err)
				assert.Equal(t, []kv.Entry{
					{
						Key:   "c",
						Value: []byte("remaining"),
					},
				}, entries)
				values, err := store.List(t.Context(), "")
				require.NoError(t, err)
				assert.Equal(t, [][]byte{[]byte("remaining")}, values)
			})
		})
	}
}
