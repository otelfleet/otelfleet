package opamp

import (
	"testing"
	"time"

	"github.com/cockroachdb/pebble/v2"
	"github.com/cockroachdb/pebble/v2/vfs"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/deployment"
	otelpebble "github.com/otelfleet/otelfleet/pkg/storage/kv/driver/pebble"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/storage/object/driver/basekv"
)

func newTestStore(t *testing.T) object.TypeURLStore {
	t.Helper()
	db, err := pebble.Open("", &pebble.Options{FS: vfs.NewMem()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	kv := otelpebble.NewKVBroker(db).KeyValue("test")
	return basekv.NewTypeURLStore(kv)
}

func connected(lastSeen time.Time) *v1alpha1.ConnectionStatus {
	return &v1alpha1.ConnectionStatus{
		State:    v1alpha1.CollectorState_COLLECTOR_STATE_CONNECTED,
		LastSeen: timestamppb.New(lastSeen),
	}
}

func register(t *testing.T, mgr deployment.Manager, id string, state *v1alpha1.ConnectionStatus) {
	t.Helper()
	require.NoError(t, mgr.Register(t.Context(), id, id))
	if state != nil {
		require.NoError(t, mgr.Instance(id).SetConnectionState(t.Context(), state))
	}
}

func connectionState(t *testing.T, mgr deployment.Manager, id string) *v1alpha1.ConnectionStatus {
	t.Helper()
	state, err := mgr.Instance(id).GetConnectionState(t.Context())
	require.NoError(t, err)
	return state
}
