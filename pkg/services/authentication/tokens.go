package authentication

import (
	"context"
	"crypto/subtle"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/otelfleet/otelfleet/pkg/api/bootstrap/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/api/bootstrap/v1alpha1/v1alpha1connect"
	"github.com/otelfleet/otelfleet/pkg/bootstrap"
	"github.com/otelfleet/otelfleet/pkg/logutil"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

var _ v1alpha1connect.TokenServiceHandler = (*AuthService)(nil)

func (a *AuthService) CreateToken(ctx context.Context, req *connect.Request[v1alpha1.CreateTokenRequest]) (*connect.Response[v1alpha1.BootstrapToken], error) {
	if err := req.Msg.Validate(); err != nil {
		return nil, grpcutil.ErrorInvalid(err)
	}
	token := bootstrap.NewToken().ToBootstrapToken()
	token.TTL = req.Msg.GetTTL()
	token.Expiry = timestamppb.New(time.Now().Add(req.Msg.GetTTL().AsDuration()))
	token.Labels = req.Msg.GetLabels()
	if err := a.tokens.Put(ctx, token.GetID(), token); err != nil {
		return nil, grpcutil.ErrorInternal(err)
	}
	return connect.NewResponse(token), nil
}

// ListTokens omits expired tokens and deletes them from the store.
func (a *AuthService) ListTokens(ctx context.Context, _ *connect.Request[emptypb.Empty]) (*connect.Response[v1alpha1.ListTokenReponse], error) {
	tokens, err := a.tokens.List(ctx)
	if err != nil {
		return nil, grpcutil.ErrorInternal(err)
	}
	now := time.Now()
	live := make([]*v1alpha1.BootstrapToken, 0, len(tokens))
	for _, token := range tokens {
		if token.GetExpiry().AsTime().After(now) {
			live = append(live, token)
			continue
		}
		if err := a.tokens.Delete(ctx, token.GetID()); err != nil && !grpcutil.IsErrorNotFound(err) {
			logutil.FromContext(ctx).With("token", token.GetID(), "err", err).Warn("failed to delete expired token")
		}
	}
	return connect.NewResponse(&v1alpha1.ListTokenReponse{Tokens: live}), nil
}

func (a *AuthService) DeleteToken(ctx context.Context, req *connect.Request[v1alpha1.DeleteTokenRequest]) (*connect.Response[emptypb.Empty], error) {
	if err := req.Msg.Validate(); err != nil {
		return nil, grpcutil.ErrorInvalid(err)
	}
	if err := a.tokens.Delete(ctx, req.Msg.GetID()); err != nil {
		if grpcutil.IsErrorNotFound(err) {
			return nil, grpcutil.ErrorNotFound(err)
		}
		return nil, grpcutil.ErrorInternal(err)
	}
	return connect.NewResponse(&emptypb.Empty{}), nil
}

// VerifyToken checks a token encoded as <id>.<secret> against the unexpired
// bootstrap tokens in the store.
func (a *AuthService) VerifyToken(ctx context.Context, raw string) error {
	parsed, err := bootstrap.ParseHex(raw)
	if err != nil {
		return status.Error(codes.Unauthenticated, "malformed token")
	}
	stored, err := a.tokens.Get(ctx, parsed.HexID())
	if grpcutil.IsErrorNotFound(err) {
		return status.Error(codes.Unauthenticated, "unknown token")
	}
	if err != nil {
		return grpcutil.ErrorInternal(err)
	}
	if subtle.ConstantTimeCompare([]byte(stored.GetSecret()), []byte(parsed.HexSecret())) != 1 {
		return status.Error(codes.Unauthenticated, "invalid token")
	}
	if !stored.GetExpiry().AsTime().After(time.Now()) {
		return status.Error(codes.Unauthenticated, "token expired")
	}
	return nil
}
