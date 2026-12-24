package services

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"connectrpc.com/connect"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Authenticate returns a gRPC status error when the request has no valid
// session.
type Authenticate func(ctx context.Context, r *http.Request) error

type AuthPolicy struct {
	tracer       trace.Tracer
	authenticate Authenticate
	// LoginURL, when set, redirects unauthenticated GET and HEAD requests to
	// the login flow instead of returning an error.
	LoginURL string
}

func (p AuthPolicy) check(ctx context.Context, r *http.Request) (err error) {
	ctx, span := p.tracer.Start(ctx, "auth.authorize")
	defer func() {
		if err != nil {
			span.SetStatus(otelcodes.Error, status.Code(err).String())
		}
		span.End()
	}()
	if p.authenticate == nil {
		return status.Error(codes.Unauthenticated, "authentication unavailable")
	}
	return p.authenticate(ctx, r)
}

func (p AuthPolicy) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := p.check(r.Context(), r)
		if err == nil {
			next.ServeHTTP(w, r)
			return
		}
		code := status.Code(err)
		if code == codes.Unauthenticated && p.LoginURL != "" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			http.Redirect(w, r, p.LoginURL+"?return_to="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
			return
		}
		writer := connect.NewErrorWriter()
		if writer.IsSupported(r) {
			_ = writer.Write(w, r, connect.NewError(connect.Code(code), errors.New(status.Convert(err).Message())))
			return
		}
		httpCode := http.StatusUnauthorized
		if code == codes.PermissionDenied {
			httpCode = http.StatusForbidden
		}
		if code != codes.Unauthenticated && code != codes.PermissionDenied {
			httpCode = http.StatusInternalServerError
		}
		http.Error(w, http.StatusText(httpCode), httpCode)
	})
}
