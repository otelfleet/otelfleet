package authenticator

import (
	"context"
	"net/http"

	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
	"github.com/otelfleet/otelfleet/pkg/util/traceutil"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type AuthMethod string

const (
	AuthMethodSession  AuthMethod = "session"
	AuthMethodNone     AuthMethod = "none"
	AuthMethodAPIToken AuthMethod = "api-token"
	AuthMethodMTLS     AuthMethod = "mtls"
)

type Connection struct {
	PrincipalID string
	Method      AuthMethod
	Scopes      []string
}

type Authenticator interface {
	AuthenticateRequest(ctx context.Context, req *http.Request) (Connection, error)
}

type noopAuthenticator struct{}

func NewNoop() Authenticator {
	return &noopAuthenticator{}
}

func (n *noopAuthenticator) AuthenticateRequest(ctx context.Context, r *http.Request) (Connection, error) {
	ctx, span := traceutil.Continue(ctx, "authenticator.AuthenticateRequest", serviceutil.Authorization, trace.WithAttributes(
		attribute.String("AuthMethod", string(AuthMethodNone)),
	))
	defer span.End()
	return Connection{Method: AuthMethodNone}, nil
}

type Func func(context.Context, *http.Request) (Connection, error)

func (f Func) AuthenticateRequest(ctx context.Context, r *http.Request) (Connection, error) {
	return f(ctx, r)
}

type connectionKey struct{}

func WithConnection(ctx context.Context, connection Connection) context.Context {
	return context.WithValue(ctx, connectionKey{}, connection)
}

func FromContext(ctx context.Context) (Connection, bool) {
	connection, ok := ctx.Value(connectionKey{}).(Connection)
	return connection, ok
}
