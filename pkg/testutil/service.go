package testutil

import (
	"context"
	"testing"

	"github.com/grafana/dskit/services"
	"github.com/stretchr/testify/require"
)

// StartService starts svc and registers cleanup that awaits termination.
func StartService(t *testing.T, ctx context.Context, svc services.Service) { //nolint:revive
	t.Helper()
	require.NoError(t, services.StartAndAwaitRunning(ctx, svc))
	t.Cleanup(func() { require.NoError(t, services.StopAndAwaitTerminated(context.Background(), svc)) })
}
