package object_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	bootstrapv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/bootstrap/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/testutil/prototestutil"
	"github.com/otelfleet/otelfleet/pkg/testutil/storagetestutil"
)

func TestProtoStorage(t *testing.T) {
	t.Parallel()

	protoSchema := storagetestutil.NewTypeURLStore(t, "")
	protoKv := object.NewKeyValueAdapter[*bootstrapv1alpha1.BootstrapToken](protoSchema)

	tok := &bootstrapv1alpha1.BootstrapToken{
		ID:     "b1",
		Secret: "TODO",
		TTL:    durationpb.New(time.Hour),
		Expiry: timestamppb.Now(),
	}

	require.NoError(t, protoKv.Put(t.Context(), "b1", tok))

	ret, err := protoKv.Get(t.Context(), "b1")
	require.NoError(t, err)
	assert.Empty(t, prototestutil.Diff(ret, tok))

	keys, err := protoKv.ListKeys(t.Context())
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"b1"}, keys)

	vals, err := protoKv.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, len(vals))
}
