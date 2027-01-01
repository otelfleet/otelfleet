package prototestutil

import (
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/anypb"
)

// MustAny packs msg into an Any and fails the test if packing fails.
func MustAny(t testing.TB, msg proto.Message) *anypb.Any {
	t.Helper()
	packed, err := anypb.New(msg)
	require.NoError(t, err)
	return packed
}

// Diff returns a protobuf-aware diff of messages or collections of messages.
func Diff(want, got any) string {
	return cmp.Diff(want, got, protocmp.Transform())
}

// ElementsMatch checks protobuf messages without regard to slice order.
func ElementsMatch[T proto.Message](t testing.TB, want, got []T) {
	t.Helper()
	if !assert.Len(t, got, len(want)) {
		return
	}
	remaining := slices.Clone(got)
	for _, expected := range want {
		index := slices.IndexFunc(remaining, func(actual T) bool {
			return Diff(expected, actual) == ""
		})
		if !assert.NotEqual(t, -1, index, "missing message %v in %v", expected, remaining) {
			return
		}
		remaining = slices.Delete(remaining, index, index+1)
	}
}
