package basekv_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	bootstrapv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/bootstrap/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/storage/object/driver/basekv"
	"github.com/otelfleet/otelfleet/pkg/testutil/prototestutil"
	"github.com/otelfleet/otelfleet/pkg/testutil/storagetestutil"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
	"github.com/otelfleet/otelfleet/pkg/util/protoutil"
)

func TestStorageSchemaProto_PutGet(t *testing.T) {
	t.Parallel()
	type tc struct {
		name string
		key  string
		msg  proto.Message
	}
	cases := []tc{
		{
			name: "duration",
			key:  "d1",
			msg:  durationpb.New(90 * time.Minute),
		},
		{
			name: "timestamp",
			key:  "t1",
			msg:  timestamppb.New(time.Unix(1_700_000_000, 0)),
		},
		{
			name: "string wrapper",
			key:  "s1",
			msg:  wrapperspb.String("hello world"),
		},
		{
			name: "bootstrap token",
			key:  "b1",
			msg: &bootstrapv1alpha1.BootstrapToken{
				ID:     "b1",
				Secret: "shhh",
				TTL:    durationpb.New(time.Hour),
				Expiry: timestamppb.New(time.Unix(42, 0)),
			},
		},
		{
			name: "key with slashes",
			key:  "nested/key/name",
			msg:  wrapperspb.String("nested"),
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			s := storagetestutil.NewTypeURLStore(t, "test")
			want := prototestutil.MustAny(t, c.msg)
			typeURL := want.GetTypeUrl()

			_, err := s.Put(ctx, typeURL, c.key, 0, want)
			require.NoError(t, err)

			got, err := s.Get(ctx, typeURL, c.key)
			require.NoError(t, err)
			assert.Empty(t, prototestutil.Diff(want, got.GetObj()))
		})
	}
}

func TestStorageSchemaProto_Get_NotFound(t *testing.T) {
	t.Parallel()
	type tc struct {
		name  string
		setup func(t *testing.T, ctx context.Context, s *basekv.StorageProtoObject, typeURL string)
		key   string
	}
	cases := []tc{
		{
			name:  "empty store",
			setup: func(*testing.T, context.Context, *basekv.StorageProtoObject, string) {},
			key:   "missing",
		},
		{
			name: "wrong key",
			setup: func(t *testing.T, ctx context.Context, s *basekv.StorageProtoObject, typeURL string) {
				packed := prototestutil.MustAny(t, wrapperspb.String("present"))
				_, err := s.Put(ctx, typeURL, "present", 0, packed)
				require.NoError(t, err)
			},
			key: "absent",
		},
		{
			name: "after delete",
			setup: func(t *testing.T, ctx context.Context, s *basekv.StorageProtoObject, typeURL string) {
				packed := prototestutil.MustAny(t, wrapperspb.String("v"))
				_, err := s.Put(ctx, typeURL, "gone", 0, packed)
				require.NoError(t, err)
				require.NoError(t, s.Delete(ctx, typeURL, "gone"))
			},
			key: "gone",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			s := storagetestutil.NewTypeURLStore(t, "test")
			typeURL := protoutil.GetTypeURL(wrapperspb.String(""))
			c.setup(t, ctx, s, typeURL)

			got, err := s.Get(ctx, typeURL, c.key)
			require.Error(t, err)
			assert.Nil(t, got)
			assert.True(t, grpcutil.IsErrorNotFound(err), "expected NotFound, got %v", err)
		})
	}
}

func TestStorageSchemaProto_Delete(t *testing.T) {
	t.Parallel()
	type tc struct {
		name       string
		key        string
		deleteKey  string
		wantGetErr bool // original key should be gone afterwards
	}
	cases := []tc{
		{
			name:       "delete existing key",
			key:        "k1",
			deleteKey:  "k1",
			wantGetErr: true,
		},
		{
			name:       "delete unrelated key leaves original",
			key:        "k1",
			deleteKey:  "other",
			wantGetErr: false,
		},
		{
			name:       "delete missing key is a no-op",
			key:        "k1",
			deleteKey:  "does-not-exist",
			wantGetErr: false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			s := storagetestutil.NewTypeURLStore(t, "test")
			packed := prototestutil.MustAny(t, wrapperspb.String("payload"))
			typeURL := packed.GetTypeUrl()
			_, err := s.Put(ctx, typeURL, c.key, 0, packed)
			require.NoError(t, err)

			require.NoError(t, s.Delete(ctx, typeURL, c.deleteKey))

			got, err := s.Get(ctx, typeURL, c.key)
			if c.wantGetErr {
				require.Error(t, err)
				assert.True(t, grpcutil.IsErrorNotFound(err), "expected NotFound, got %v", err)
			} else {
				require.NoError(t, err)
				assert.Empty(t, prototestutil.Diff(packed, got.GetObj()))
			}
		})
	}
}

func TestStorageSchemaProto_ListKeys(t *testing.T) {
	t.Parallel()
	// two distinct proto types => two distinct typeURLs, used to assert that
	// listing one type never leaks the keys of another.
	typeStr := protoutil.GetTypeURL(wrapperspb.String(""))
	typeDur := protoutil.GetTypeURL(durationpb.New(0))

	type entry struct {
		typeURL string
		key     string
	}
	type tc struct {
		name     string
		queryURL string
		wantKeys []string
	}

	entries := []entry{
		{typeStr, "a"},
		{typeStr, "b"},
		{typeStr, "c"},
		{typeDur, "d"},
	}
	cases := []tc{
		{
			name:     "string type keys",
			queryURL: typeStr,
			wantKeys: []string{"a", "b", "c"},
		},
		{
			name:     "duration type keys",
			queryURL: typeDur,
			wantKeys: []string{"d"},
		},
		{
			name:     "unknown type is empty",
			queryURL: "type.googleapis.com/google.protobuf.BoolValue",
			wantKeys: []string{},
		},
	}

	ctx := context.Background()
	s := storagetestutil.NewTypeURLStore(t, "test")
	for _, e := range entries {
		_, err := s.Put(ctx, e.typeURL, e.key, 0, anyForType(t, e.typeURL))
		require.NoError(t, err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			keys, err := s.ListKeys(ctx, c.queryURL)
			require.NoError(t, err)
			assert.ElementsMatch(t, c.wantKeys, keys)
		})
	}
}

func TestStorageSchemaProto_List(t *testing.T) {
	t.Parallel()
	type tc struct {
		name     string
		queryURL string
		wantVals []*anypb.Any
	}

	av1 := prototestutil.MustAny(t, wrapperspb.String("one"))
	typeStr := av1.GetTypeUrl()
	av2 := prototestutil.MustAny(t, wrapperspb.String("two"))
	adur := prototestutil.MustAny(t, durationpb.New(time.Second))
	typeDur := adur.GetTypeUrl()

	ctx := context.Background()
	s := storagetestutil.NewTypeURLStore(t, "test")
	_, err := s.Put(ctx, typeStr, "k1", 0, av1)
	require.NoError(t, err)
	_, err = s.Put(ctx, typeStr, "k2", 0, av2)
	require.NoError(t, err)
	_, err = s.Put(ctx, typeDur, "k3", 0, adur)
	require.NoError(t, err)

	cases := []tc{
		{
			name:     "lists all values for a type",
			queryURL: typeStr,
			wantVals: []*anypb.Any{av1, av2},
		},
		{
			name:     "isolated per type",
			queryURL: typeDur,
			wantVals: []*anypb.Any{adur},
		},
		{
			name:     "unknown type is empty",
			queryURL: "type.googleapis.com/google.protobuf.BoolValue",
			wantVals: []*anypb.Any{},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := s.List(ctx, c.queryURL)
			require.NoError(t, err)
			values := make([]*anypb.Any, len(got))
			for i, obj := range got {
				values[i] = obj.GetObj()
			}
			prototestutil.ElementsMatch(t, c.wantVals, values)
		})
	}
}

// anyForType constructs a valid Any for one of the type URLs used above.
func anyForType(t *testing.T, typeURL string) *anypb.Any {
	t.Helper()
	durURL := protoutil.GetTypeURL(durationpb.New(0))
	if typeURL == durURL {
		a := prototestutil.MustAny(t, durationpb.New(time.Second))
		return a
	}
	a := prototestutil.MustAny(t, wrapperspb.String("v"))
	return a
}
