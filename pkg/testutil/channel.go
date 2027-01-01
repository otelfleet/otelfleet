package testutil

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Receive waits for a value from an open channel.
func Receive[T any](t *testing.T, ch <-chan T, timeout time.Duration) T {
	t.Helper()
	select {
	case value, ok := <-ch:
		require.True(t, ok, "channel closed early")
		return value
	case <-time.After(timeout):
		require.FailNow(t, "channel receive timeout")
		var zero T
		return zero
	}
}

// ReceiveN allows timeout for each of n values.
func ReceiveN[T any](t *testing.T, ch <-chan T, n int, timeout time.Duration) []T {
	t.Helper()
	values := make([]T, n)
	for i := range values {
		values[i] = Receive(t, ch, timeout)
	}
	return values
}

// ReceiveUntilClosed drains ch until it closes or the timeout expires.
func ReceiveUntilClosed[T any](t *testing.T, ch <-chan T, timeout time.Duration) {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-deadline:
			require.FailNow(t, "channel closure timeout")
		}
	}
}
