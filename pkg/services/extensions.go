package services

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/otelconnect"
	"github.com/gorilla/mux"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	"github.com/otelfleet/otelfleet/pkg/logutil"
	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
)

type HTTPRegistrar interface {
	WithAuth(AuthPolicy) HTTPRegistrar
	Router() *mux.Router
	ConnectOptions() []connect.HandlerOption
	Handle(pattern string, handler http.Handler) *mux.Route
	HandleFunc(pattern string, handler http.HandlerFunc) *mux.Route
	HandlePrefix(prefix string, handler http.Handler) *mux.Route
}

type GRPCRegistrar interface {
	WithAuth(AuthPolicy) GRPCRegistrar
	RegisterService(desc *grpc.ServiceDesc, impl any)
}

type TracerProviderFactory interface {
	Provider(service serviceutil.Module) trace.TracerProvider
}

type HTTPInstrumentation struct {
	Authenticator  authenticator.Authenticator
	router         *mux.Router
	logger         *slog.Logger
	tracers        TracerProviderFactory
	connectOptions []connect.HandlerOption
}

func NewHTTPInstrumentation(router *mux.Router, logger *slog.Logger, tracers TracerProviderFactory, opts ...connect.HandlerOption) *HTTPInstrumentation {
	return &HTTPInstrumentation{
		router: router, logger: logger, tracers: tracers,
		connectOptions: append([]connect.HandlerOption(nil), opts...),
	}
}

func (i *HTTPInstrumentation) ForService(name serviceutil.Module) HTTPRegistrar {
	logger := i.logger.With("service", name.Str())
	tp := i.tracers.Provider(name)
	otelInterceptor, err := otelconnect.NewInterceptor(
		otelconnect.WithTracerProvider(tp),
		otelconnect.WithFilter(func(ctx context.Context, spec connect.Spec) bool {
			return spec.IsClient || !hasHTTPSpan(ctx)
		}),
		otelconnect.WithPropagator(otel.GetTextMapPropagator()),
		otelconnect.WithTrustRemote(),
		otelconnect.WithoutMetrics(),
		otelconnect.WithoutServerPeerAttributes(),
	)
	if err != nil {
		panic(err) // All options are static and validated by construction.
	}
	opts := []connect.HandlerOption{connect.WithInterceptors(
		otelInterceptor,
		connectLoggingInterceptor{logger: logger},
	)}
	opts = append(opts, i.connectOptions...)
	return &httpRegistrar{
		authenticator: i.Authenticator, router: i.router, logger: logger, tracerProvider: tp, connectOptions: opts,
		authTracer: i.tracers.Provider(serviceutil.Authorization).Tracer("github.com/otelfleet/otelfleet/auth"),
	}
}

// ConnectClientOptions instruments an outbound Connect client. The interceptor
// injects the active context into request headers, allowing a remote service's
// server span to continue the caller's trace.
func ConnectClientOptions(tp trace.TracerProvider) ([]connect.ClientOption, error) {
	interceptor, err := otelconnect.NewInterceptor(
		otelconnect.WithTracerProvider(tp),
		otelconnect.WithPropagator(otel.GetTextMapPropagator()),
		otelconnect.WithTrustRemote(),
		otelconnect.WithoutMetrics(),
		otelconnect.WithoutServerPeerAttributes(),
	)
	if err != nil {
		return nil, err
	}
	return []connect.ClientOption{connect.WithInterceptors(interceptor)}, nil
}

type httpRegistrar struct {
	authTracer     trace.Tracer
	traced         bool
	authenticator  authenticator.Authenticator
	router         *mux.Router
	logger         *slog.Logger
	tracerProvider trace.TracerProvider
	connectOptions []connect.HandlerOption
}

func (r *httpRegistrar) WithAuth(policy AuthPolicy) HTTPRegistrar {
	clone := *r
	if policy.Authenticator == nil {
		policy.Authenticator = r.authenticator
	}
	clone.router = r.router.NewRoute().Subrouter()
	policy.tracer = r.authTracer
	clone.router.Use(func(next http.Handler) http.Handler {
		return r.wrapHTTP(policy.middleware(next))
	})
	clone.traced = true
	return &clone
}

func (r *httpRegistrar) Router() *mux.Router { return r.router }
func (r *httpRegistrar) ConnectOptions() []connect.HandlerOption {
	return append([]connect.HandlerOption(nil), r.connectOptions...)
}
func (r *httpRegistrar) Handle(pattern string, handler http.Handler) *mux.Route {
	return r.router.Handle(pattern, r.wrapHTTP(handler))
}
func (r *httpRegistrar) HandleFunc(pattern string, handler http.HandlerFunc) *mux.Route {
	return r.Handle(pattern, handler)
}
func (r *httpRegistrar) HandlePrefix(prefix string, handler http.Handler) *mux.Route {
	return r.router.PathPrefix(prefix).Handler(r.wrapHTTP(handler))
}
func (r *httpRegistrar) wrapHTTP(next http.Handler) http.Handler {
	if r.traced {
		return next
	}
	logged := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		started := time.Now()
		logger := requestLogger(r.logger, req.Context()).With("method", req.Method, "path", req.URL.Path)
		ctx := context.WithValue(req.Context(), httpSpanKey{}, true)
		req = req.WithContext(logutil.WithContext(ctx, logger))
		next.ServeHTTP(w, req)
		logger.Log(req.Context(), logutil.LevelTrace, "request completed", "duration", time.Since(started))
	})
	return otelhttp.NewHandler(logged, "http.server",
		otelhttp.WithTracerProvider(r.tracerProvider),
		otelhttp.WithSpanNameFormatter(func(_ string, req *http.Request) string {
			if route := mux.CurrentRoute(req); route != nil {
				if template, err := route.GetPathTemplate(); err == nil {
					return req.Method + " " + template
				}
			}
			return req.Method + " " + req.URL.Path
		}),
	)
}

type httpSpanKey struct{}

func hasHTTPSpan(ctx context.Context) bool {
	wrapped, _ := ctx.Value(httpSpanKey{}).(bool)
	return wrapped
}

func recordRPCSpan(ctx context.Context, spec connect.Spec, peer connect.Peer, err error) {
	if spec.IsClient || !hasHTTPSpan(ctx) {
		return
	}
	service, method, _ := strings.Cut(strings.TrimPrefix(spec.Procedure, "/"), "/")
	protocol := peer.Protocol
	switch protocol {
	case connect.ProtocolConnect:
		protocol = "connect_rpc"
	case connect.ProtocolGRPC, connect.ProtocolGRPCWeb:
		protocol = "grpc"
	}
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(
		attribute.String("rpc.system", protocol),
		attribute.String("rpc.service", service),
		attribute.String("rpc.method", method),
	)
	if err != nil && !connect.IsNotModifiedError(err) {
		code := connect.CodeOf(err)
		span.SetStatus(otelcodes.Error, code.String())
		if protocol == "connect_rpc" {
			span.SetAttributes(attribute.String("rpc.connect_rpc.error_code", code.String()))
		}
	}
	if protocol == "grpc" {
		code := 0
		if err != nil {
			code = int(connect.CodeOf(err))
		}
		span.SetAttributes(attribute.Int("rpc.grpc.status_code", code))
	}
}

type connectLoggingInterceptor struct{ logger *slog.Logger }

func (i connectLoggingInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		started := time.Now()
		logger := requestLogger(i.logger, ctx).With("procedure", req.Spec().Procedure)
		resp, err := next(logutil.WithContext(ctx, logger), req)
		recordRPCSpan(ctx, req.Spec(), req.Peer(), err)
		logger.Log(ctx, logutil.LevelTrace, "request completed", "duration", time.Since(started), "code", connect.CodeOf(err))
		return resp, err
	}
}
func (i connectLoggingInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}
func (i connectLoggingInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		started := time.Now()
		logger := requestLogger(i.logger, ctx).With("procedure", conn.Spec().Procedure)
		err := next(logutil.WithContext(ctx, logger), conn)
		recordRPCSpan(ctx, conn.Spec(), conn.Peer(), err)
		logger.Log(ctx, logutil.LevelTrace, "request completed", "duration", time.Since(started), "code", connect.CodeOf(err))
		return err
	}
}
func requestLogger(logger *slog.Logger, ctx context.Context) *slog.Logger {
	spanContext := trace.SpanContextFromContext(ctx)
	if spanContext.IsValid() {
		return logger.With("trace_id", spanContext.TraceID().String(), "span_id", spanContext.SpanID().String())
	}
	return logger
}

func GRPCUnaryInstrumentation(logger *slog.Logger, tp trace.TracerProvider) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		ctx, span := tp.Tracer("github.com/otelfleet/otelfleet/grpc").Start(ctx, info.FullMethod, trace.WithSpanKind(trace.SpanKindServer))
		defer span.End()
		reqLog := requestLogger(logger, ctx).With("procedure", info.FullMethod)
		started := time.Now()
		resp, err := handler(logutil.WithContext(ctx, reqLog), req)
		reqLog.Log(ctx, logutil.LevelTrace, "request completed", "duration", time.Since(started), "error", err)
		return resp, err
	}
}

func GRPCStreamInstrumentation(logger *slog.Logger, tp trace.TracerProvider) grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx, span := tp.Tracer("github.com/otelfleet/otelfleet/grpc").Start(stream.Context(), info.FullMethod, trace.WithSpanKind(trace.SpanKindServer))
		defer span.End()
		reqLog := requestLogger(logger, ctx).With("procedure", info.FullMethod)
		started := time.Now()
		err := handler(srv, contextServerStream{ServerStream: stream, ctx: logutil.WithContext(ctx, reqLog)})
		reqLog.Log(ctx, logutil.LevelTrace, "request completed", "duration", time.Since(started), "error", err)
		return err
	}
}

type contextServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s contextServerStream) Context() context.Context { return s.ctx }

type HTTPService interface {
	ConfigureHTTP(HTTPRegistrar)
}

type GRPCInstrumentation struct {
	authTracer    trace.Tracer
	server        *grpc.Server
	Authenticator authenticator.Authenticator
	policy        *AuthPolicy
}

func NewGRPCInstrumentation(server *grpc.Server, tracers TracerProviderFactory) *GRPCInstrumentation {
	return &GRPCInstrumentation{server: server, authTracer: tracers.Provider(serviceutil.Authorization).Tracer("github.com/otelfleet/otelfleet/auth")}
}
func (i *GRPCInstrumentation) Registrar() GRPCRegistrar { return i }
func (i *GRPCInstrumentation) WithAuth(policy AuthPolicy) GRPCRegistrar {
	clone := *i
	if policy.Authenticator == nil {
		policy.Authenticator = i.Authenticator
	}
	policy.tracer = i.authTracer
	clone.policy = &policy
	return &clone
}
func (i *GRPCInstrumentation) RegisterService(desc *grpc.ServiceDesc, impl any) {
	if i.policy != nil {
		desc = i.policy.serviceDesc(desc)
	}
	i.server.RegisterService(desc, impl)
}

type GRPCService interface {
	ConfigureGRPC(GRPCRegistrar)
}
