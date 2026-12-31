package session_test

import (
	"testing"
	"time"

	"github.com/cockroachdb/pebble/v2"
	"github.com/cockroachdb/pebble/v2/vfs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/api/auth/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/auth/session"
	otelpebble "github.com/otelfleet/otelfleet/pkg/storage/kv/driver/pebble"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/storage/object/driver/basekv"
)

func newTestStore(t *testing.T) (*session.Store, object.KeyValue[*v1alpha1.Session]) {
	t.Helper()
	db, err := pebble.Open("", &pebble.Options{FS: vfs.NewMem()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	schema := basekv.NewTypeURLStore(otelpebble.NewKVBroker(db).KeyValue("test"))
	sessions := object.NewKeyValueAdapter[*v1alpha1.Session](schema)
	return session.NewStore(object.NewKeyValueAdapter[*v1alpha1.User](schema), sessions), sessions
}

func fooUser(name string) *v1alpha1.User {
	return &v1alpha1.User{Issuer: "https://idp.example.com", Subject: "foo", Name: name}
}

func TestStore(t *testing.T) {
	t.Parallel()
	future := time.Now().Add(time.Hour)

	t.Run("create then lookup", func(t *testing.T) {
		store, _ := newTestStore(t)
		token, err := store.Create(t.Context(), fooUser("foo"), "id-token", future)
		require.NoError(t, err)

		got, err := store.Lookup(t.Context(), token)
		require.NoError(t, err)
		assert.Equal(t, "id-token", got.GetIdToken())
		user, err := store.User(t.Context(), got.GetUserId())
		require.NoError(t, err)
		assert.Equal(t, "foo", user.GetName())
	})

	t.Run("stored keys are not the token", func(t *testing.T) {
		store, sessions := newTestStore(t)
		token, err := store.Create(t.Context(), fooUser("foo"), "id-token", future)
		require.NoError(t, err)

		keys, err := sessions.ListKeys(t.Context())
		require.NoError(t, err)
		require.Len(t, keys, 1)
		assert.NotEqual(t, token, keys[0])
	})

	t.Run("unknown token", func(t *testing.T) {
		store, _ := newTestStore(t)
		_, err := store.Lookup(t.Context(), "missing")
		assert.ErrorIs(t, err, session.ErrNoSession)
	})

	t.Run("expired", func(t *testing.T) {
		store, _ := newTestStore(t)
		token, err := store.Create(t.Context(), fooUser("foo"), "id-token", time.Now().Add(-time.Minute))
		require.NoError(t, err)
		_, err = store.Lookup(t.Context(), token)
		assert.ErrorIs(t, err, session.ErrNoSession)
	})

	t.Run("create leaves the argument unchanged", func(t *testing.T) {
		store, _ := newTestStore(t)
		user := fooUser("foo")
		_, err := store.Create(t.Context(), user, "id-token", future)
		require.NoError(t, err)
		assert.Empty(t, user.GetId())
	})

	t.Run("delete", func(t *testing.T) {
		store, _ := newTestStore(t)
		token, err := store.Create(t.Context(), fooUser("foo"), "id-token", future)
		require.NoError(t, err)
		require.NoError(t, store.Delete(t.Context(), token))
		_, err = store.Lookup(t.Context(), token)
		assert.ErrorIs(t, err, session.ErrNoSession)
	})

	t.Run("sessions of one user are independent", func(t *testing.T) {
		store, _ := newTestStore(t)
		first, err := store.Create(t.Context(), fooUser("foo"), "id-token", future)
		require.NoError(t, err)
		second, err := store.Create(t.Context(), fooUser("foo"), "id-token", future)
		require.NoError(t, err)
		assert.NotEqual(t, first, second)

		require.NoError(t, store.Delete(t.Context(), first))
		_, err = store.Lookup(t.Context(), first)
		assert.ErrorIs(t, err, session.ErrNoSession)
		_, err = store.Lookup(t.Context(), second)
		assert.NoError(t, err)
	})

	t.Run("second create updates the user", func(t *testing.T) {
		store, _ := newTestStore(t)
		token, err := store.Create(t.Context(), fooUser("foo"), "id-token", future)
		require.NoError(t, err)
		_, err = store.Create(t.Context(), fooUser("bar"), "id-token", future)
		require.NoError(t, err)

		got, err := store.Lookup(t.Context(), token)
		require.NoError(t, err)
		user, err := store.User(t.Context(), got.GetUserId())
		require.NoError(t, err)
		assert.Equal(t, "bar", user.GetName())
	})
}
