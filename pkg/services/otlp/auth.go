package otlp

import (
	"context"

	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
)

func AuthenticatedConnectionFromContext(ctx context.Context) (authenticator.Connection, bool) {
	return authenticator.FromContext(ctx)
}

func CollectorIdentityFromContext(ctx context.Context) (string, bool) {
	connection, ok := AuthenticatedConnectionFromContext(ctx)
	return connection.PrincipalID, ok
}
