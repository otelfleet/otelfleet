package resource_test

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/cockroachdb/pebble/v2"
	"github.com/cockroachdb/pebble/v2/vfs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	bootstrapv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/bootstrap/v1alpha1"
	commonv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/common/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/api/resources/v1alpha1"
	routev1alpha1 "github.com/otelfleet/otelfleet/pkg/api/route/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/services/resource"
	otelpebble "github.com/otelfleet/otelfleet/pkg/storage/kv/driver/pebble"
	"github.com/otelfleet/otelfleet/pkg/storage/object/driver/basekv"
	"github.com/otelfleet/otelfleet/pkg/util/protoutil"
)

const key = "foo"

func newServer(t *testing.T) *resource.Server {
	t.Helper()
	db, err := pebble.Open("", &pebble.Options{FS: vfs.NewMem()})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })
	return resource.NewServer(basekv.NewTypeURLStore(otelpebble.NewKVBroker(db).KeyValue("test")))
}

func routerWithDefault(config string) *routev1alpha1.Router {
	return &routev1alpha1.Router{
		DefaultConfig: &commonv1alpha1.CollectorConfig{
			ContentType: "application/yaml",
			Content:     []byte(config),
		},
	}
}

func putRequest(typeURL string, msg proto.Message) *connect.Request[v1alpha1.PutEntityRequest] {
	return connect.NewRequest(&v1alpha1.PutEntityRequest{
		Entity: &v1alpha1.ResourceEntity{
			TypeUrl: typeURL,
			Key:     key,
			Obj:     protoutil.NewAny(msg),
		},
	})
}

func TestPutEntity(t *testing.T) {
	t.Parallel()
	routerURL := protoutil.GetTypeURL(&routev1alpha1.Router{})
	getRequest := connect.NewRequest(&v1alpha1.GetEntityRequest{TypeUrl: routerURL, Key: key})

	t.Run("stores a valid router", func(t *testing.T) {
		s := newServer(t)
		want := routerWithDefault("receivers: {nop: }")
		_, err := s.PutEntity(t.Context(), putRequest(routerURL, want))
		require.NoError(t, err)

		resp, err := s.GetEntity(t.Context(), getRequest)
		require.NoError(t, err)
		got := &routev1alpha1.Router{}
		require.NoError(t, resp.Msg.GetEntity().GetObj().UnmarshalTo(got))
		assert.True(t, proto.Equal(want, got))
	})

	t.Run("rejected routers keep the stored one", func(t *testing.T) {
		s := newServer(t)
		_, err := s.PutEntity(t.Context(), putRequest(routerURL, routerWithDefault("receivers: {nop: }")))
		require.NoError(t, err)
		before, err := s.GetEntity(t.Context(), getRequest)
		require.NoError(t, err)

		for name, msg := range map[string]proto.Message{
			"malformed yaml":       routerWithDefault("receivers: ["),
			"invalid component id": routerWithDefault("receivers: {1nop: }"),
			"mismatched type":      &bootstrapv1alpha1.BootstrapToken{},
		} {
			_, err := s.PutEntity(t.Context(), putRequest(routerURL, msg))
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), name)
		}

		after, err := s.GetEntity(t.Context(), getRequest)
		require.NoError(t, err)
		assert.True(t, proto.Equal(before.Msg, after.Msg))
	})

	t.Run("rejects types other than router", func(t *testing.T) {
		token := &bootstrapv1alpha1.BootstrapToken{}
		_, err := newServer(t).PutEntity(t.Context(), putRequest(protoutil.GetTypeURL(token), token))
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	})
}
