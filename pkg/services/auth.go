package services

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"

	"connectrpc.com/connect"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

type AuthPolicy struct {
	tracer        trace.Tracer
	Authenticator authenticator.Authenticator
	Scopes        []string
	LoginURL      string
}

func (p AuthPolicy) authenticate(ctx context.Context, r *http.Request) (_ context.Context, err error) {
	authCtx, span := p.tracer.Start(ctx, "auth.authorize")
	defer func() {
		if err != nil {
			span.SetStatus(otelcodes.Error, status.Code(err).String())
		}
		span.End()
	}()
	if p.Authenticator == nil {
		return ctx, status.Error(codes.Unauthenticated, "authenticator unavailable")
	}
	connection, err := p.Authenticator.AuthenticateRequest(authCtx, r)
	if err != nil {
		return ctx, err
	}
	span.SetAttributes(attribute.String("auth.method", string(connection.Method)))
	if connection.Method != authenticator.AuthMethodNone {
		for _, scope := range p.Scopes {
			if !slices.Contains(connection.Scopes, scope) {
				return ctx, status.Error(codes.PermissionDenied, "required scope: "+scope)
			}
		}
	}
	return authenticator.WithConnection(ctx, connection), nil
}

func (p AuthPolicy) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, err := p.authenticate(r.Context(), r)
		if err == nil {
			next.ServeHTTP(w, r.WithContext(ctx))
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

func grpcRequest(ctx context.Context, method string) *http.Request {
	r := &http.Request{Method: http.MethodPost, URL: &url.URL{Path: method}, Header: make(http.Header)}
	md, _ := metadata.FromIncomingContext(ctx)
	for key, values := range md {
		for _, value := range values {
			r.Header.Add(key, value)
		}
	}
	if remote, ok := peer.FromContext(ctx); ok {
		if tls, ok := remote.AuthInfo.(credentials.TLSInfo); ok {
			r.TLS = &tls.State
		}
	}
	return r.WithContext(ctx)
}

func (p AuthPolicy) serviceDesc(desc *grpc.ServiceDesc) *grpc.ServiceDesc {
	copy := *desc
	copy.Methods = slices.Clone(desc.Methods)
	for i, method := range copy.Methods {
		copy.Methods[i].Handler = func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
			fullMethod := "/" + desc.ServiceName + "/" + method.MethodName
			auth := func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
				ctx, err := p.authenticate(ctx, grpcRequest(ctx, fullMethod))
				if err != nil {
					return nil, err
				}
				return next(ctx, req)
			}
			chained := auth
			if interceptor != nil {
				chained = func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
					return interceptor(ctx, req, info, func(ctx context.Context, req any) (any, error) { return auth(ctx, req, info, next) })
				}
			}
			return method.Handler(srv, ctx, dec, chained)
		}
	}
	copy.Streams = slices.Clone(desc.Streams)
	for i, stream := range copy.Streams {
		copy.Streams[i].Handler = func(srv any, conn grpc.ServerStream) error {
			ctx, err := p.authenticate(conn.Context(), grpcRequest(conn.Context(), "/"+desc.ServiceName+"/"+stream.StreamName))
			if err != nil {
				return err
			}
			return stream.Handler(srv, contextServerStream{ServerStream: conn, ctx: ctx})
		}
	}
	return &copy
}
