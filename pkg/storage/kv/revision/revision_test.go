package revision_test

import (
	"context"
	"testing"

	"github.com/cockroachdb/pebble/v2"
	"github.com/cockroachdb/pebble/v2/vfs"
	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	otelpebble "github.com/otelfleet/otelfleet/pkg/storage/kv/driver/pebble"
	"github.com/otelfleet/otelfleet/pkg/storage/object/driver/basekv"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

// newSchema wires a StorageSchemaProto on top of a real (in-memory) KV, so the
// tests observe end-to-end behaviour rather than a hand-rolled fake.
func newSchema(t *testing.T) *basekv.StorageProtoObject {
	t.Helper()
	db, err := pebble.Open("", &pebble.Options{FS: vfs.NewMem()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	kv := otelpebble.NewKVBroker(db).KeyValue("test")
	return basekv.NewTypeURLStore(kv)
}

func mustAny(t *testing.T, msg proto.Message) (string, *anypb.Any) {
	t.Helper()
	packed, err := anypb.New(msg)
	require.NoError(t, err)
	return packed.GetTypeUrl(), packed
}

func mustAnyNoType(t *testing.T, msg proto.Message) *anypb.Any {
	t.Helper()
	packed, err := anypb.New(msg)
	require.NoError(t, err)
	return packed
}

func anyDiff(want, got *anypb.Any) string {
	return cmp.Diff(want, got, protocmp.Transform())
}

func putAny(ctx context.Context, t *testing.T, s *basekv.StorageProtoObject, typeURL, key string, obj *anypb.Any) {
	t.Helper()
	_, err := s.Put(ctx, typeURL, key, 0, obj)
	require.NoError(t, err)
}

func TestRevision_UnconditionalPutIncrements(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSchema(t)
	typeURL, a1 := mustAny(t, wrapperspb.String("one"))
	_, a2 := mustAny(t, wrapperspb.String("two"))

	first, err := s.Put(ctx, typeURL, "k", 0, a1)
	require.NoError(t, err)
	assert.Equal(t, uint64(1), first.GetRevision())

	second, err := s.Put(ctx, typeURL, "k", 0, a2)
	require.NoError(t, err)
	assert.Equal(t, uint64(2), second.GetRevision())
}

func TestRevision_CAS(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	typeURL, a1 := mustAny(t, wrapperspb.String("one"))
	_, a2 := mustAny(t, wrapperspb.String("two"))

	type step struct {
		revision uint64
		wantCode codes.Code // OK == codes.OK
		wantRev  uint64
	}
	cases := []struct {
		name  string
		steps []step
	}{
		{
			name: "create then next revision",
			steps: []step{
				{revision: 1, wantRev: 1},
				{revision: 2, wantRev: 2},
			},
		},
		{
			name: "equal to current is a conflict",
			steps: []step{
				{revision: 1, wantRev: 1},
				{revision: 1, wantCode: codes.Aborted},
			},
		},
		{
			name: "below current is invalid",
			steps: []step{
				{revision: 1, wantRev: 1},
				{revision: 2, wantRev: 2},
				{revision: 1, wantCode: codes.InvalidArgument},
			},
		},
		{
			name: "gap above next is invalid",
			steps: []step{
				{revision: 1, wantRev: 1},
				{revision: 3, wantCode: codes.InvalidArgument},
			},
		},
		{
			name: "create with a gap is invalid",
			steps: []step{
				{revision: 2, wantCode: codes.InvalidArgument},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newSchema(t)
			for i, st := range c.steps {
				payload := a1
				if i%2 == 1 {
					payload = a2
				}
				got, err := s.Put(ctx, typeURL, "k", st.revision, payload)
				if st.wantCode != codes.OK {
					require.Error(t, err)
					assert.True(t, grpcutil.IsError(st.wantCode, err), "step %d: want %s, got %v", i, st.wantCode, err)
					continue
				}
				require.NoError(t, err)
				assert.Equal(t, st.wantRev, got.GetRevision())
			}
		})
	}
}

func TestRevision_NoOpUpdateKeepsRevision(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSchema(t)
	typeURL, a := mustAny(t, wrapperspb.String("same"))

	first, err := s.Put(ctx, typeURL, "k", 0, a)
	require.NoError(t, err)
	require.Equal(t, uint64(1), first.GetRevision())

	_, sameContent := mustAny(t, wrapperspb.String("same"))
	second, err := s.Put(ctx, typeURL, "k", 0, sameContent)
	require.NoError(t, err)
	assert.Equal(t, uint64(1), second.GetRevision())
	assert.Equal(t, first.GetHash(), second.GetHash())
}

func TestRevision_GetByRevision(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSchema(t)
	typeURL, a1 := mustAny(t, wrapperspb.String("one"))
	_, a2 := mustAny(t, wrapperspb.String("two"))

	_, err := s.Put(ctx, typeURL, "k", 0, a1)
	require.NoError(t, err)
	_, err = s.Put(ctx, typeURL, "k", 0, a2)
	require.NoError(t, err)

	old, err := s.GetRevision(ctx, typeURL, "k", 1)
	require.NoError(t, err)
	assert.Empty(t, anyDiff(a1, old.GetObj()))

	latest, err := s.Get(ctx, typeURL, "k")
	require.NoError(t, err)
	assert.Empty(t, anyDiff(a2, latest.GetObj()))
	assert.Equal(t, uint64(2), latest.GetRevision())
}

func TestRevision_DeleteThenRecreateIsMonotonic(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newSchema(t)
	typeURL, a := mustAny(t, wrapperspb.String("v"))

	_, err := s.Put(ctx, typeURL, "k", 0, a)
	require.NoError(t, err)
	require.NoError(t, s.Delete(ctx, typeURL, "k"))

	_, err = s.Get(ctx, typeURL, "k")
	require.True(t, grpcutil.IsErrorNotFound(err))

	recreated, err := s.Put(ctx, typeURL, "k", 0, a)
	require.NoError(t, err)
	assert.Equal(t, uint64(3), recreated.GetRevision())
}

func TestRevision_History(t *testing.T) {
	t.Parallel()
	s := newSchema(t)
	type testcase struct {
		limit    uint64
		offset   uint64
		expected []*anypb.Any
	}
	ctx := t.Context()
	for i := range 50 {
		typeURL, v := mustAny(t, &wrappers.Int64Value{
			Value: int64(i),
		})
		_, err := s.Put(ctx, typeURL, "foo", 0, v)
		require.NoError(t, err)
	}

	val := func(i int64) *anypb.Any {
		return mustAnyNoType(t, &wrappers.Int64Value{Value: i})
	}

	tcs := []testcase{
		{
			limit:    5,
			offset:   0,
			expected: []*anypb.Any{val(49), val(48), val(47), val(46), val(45)},
		},
		{
			limit:    5,
			offset:   5,
			expected: []*anypb.Any{val(44), val(43), val(42), val(41), val(40)},
		},
		{
			limit:    0,
			offset:   49,
			expected: []*anypb.Any{val(0)},
		},
		{
			limit:    0,
			offset:   50,
			expected: []*anypb.Any{},
		},
	}
	typeURL, _ := mustAny(t, &wrappers.Int64Value{
		Value: int64(0),
	})
	for _, tc := range tcs {
		resp, err := s.History(ctx, typeURL, "foo", tc.offset, tc.limit)
		require.NoError(t, err)
		got := make([]*anypb.Any, len(resp.Objs))
		for i, obj := range resp.Objs {
			got[i] = obj.GetObj()
		}
		assert.Empty(t, cmp.Diff(tc.expected, got, protocmp.Transform()))
	}
}
