package authentication

import (
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/otelfleet/otelfleet/pkg/api/bootstrap/v1alpha1"
)

func TestTokenService(t *testing.T) {
	t.Parallel()
	newService := func(t *testing.T) *AuthService {
		return NewAuthService(gatewayURL, nil, newSessionStore(t), newTokenStore(t))
	}
	list := func(t *testing.T, svc *AuthService) []*v1alpha1.BootstrapToken {
		t.Helper()
		resp, err := svc.ListTokens(t.Context(), connect.NewRequest(&emptypb.Empty{}))
		require.NoError(t, err)
		return resp.Msg.GetTokens()
	}

	t.Run("create, list and delete", func(t *testing.T) {
		svc := newService(t)
		before := time.Now()
		created, err := svc.CreateToken(t.Context(), connect.NewRequest(&v1alpha1.CreateTokenRequest{
			TTL:    durationpb.New(time.Hour),
			Labels: map[string]string{"env": "prod"},
		}))
		require.NoError(t, err)
		token := created.Msg
		assert.NotEmpty(t, token.GetID())
		assert.NotEmpty(t, token.GetSecret())
		assert.Equal(t, time.Hour, token.GetTTL().AsDuration())
		assert.Equal(t, map[string]string{"env": "prod"}, token.GetLabels())
		assert.WithinRange(t, token.GetExpiry().AsTime(), before.Add(time.Hour), time.Now().Add(time.Hour))

		tokens := list(t, svc)
		require.Len(t, tokens, 1)
		assert.Equal(t, token.GetID(), tokens[0].GetID())

		_, err = svc.DeleteToken(t.Context(), connect.NewRequest(&v1alpha1.DeleteTokenRequest{ID: token.GetID()}))
		require.NoError(t, err)
		assert.Empty(t, list(t, svc))
	})

	t.Run("expired tokens are omitted and removed", func(t *testing.T) {
		svc := newService(t)
		expired := &v1alpha1.BootstrapToken{ID: "expired", Expiry: timestamppb.New(time.Now().Add(-time.Minute))}
		require.NoError(t, svc.tokens.Put(t.Context(), expired.GetID(), expired))

		assert.Empty(t, list(t, svc))
		keys, err := svc.tokens.ListKeys(t.Context())
		require.NoError(t, err)
		assert.Empty(t, keys)
	})

	t.Run("verify token", func(t *testing.T) {
		svc := newService(t)
		created, err := svc.CreateToken(t.Context(), connect.NewRequest(&v1alpha1.CreateTokenRequest{TTL: durationpb.New(time.Hour)}))
		require.NoError(t, err)
		token := created.Msg
		raw := token.GetID() + "." + token.GetSecret()
		require.NoError(t, svc.VerifyToken(t.Context(), raw))

		expired := &v1alpha1.BootstrapToken{
			ID:     "aaaaaaaaaaaa",
			Secret: token.GetSecret(),
			Expiry: timestamppb.New(time.Now().Add(-time.Minute)),
		}
		require.NoError(t, svc.tokens.Put(t.Context(), expired.GetID(), expired))
		wrongSecret := token.GetID() + "." + strings.Repeat("0", len(token.GetSecret()))

		for name, raw := range map[string]string{
			"empty":        "",
			"malformed":    "not-a-token",
			"unknown":      "bbbbbbbbbbbb." + token.GetSecret(),
			"wrong secret": wrongSecret,
			"expired":      expired.GetID() + "." + expired.GetSecret(),
		} {
			assert.Equal(t, codes.Unauthenticated, status.Code(svc.VerifyToken(t.Context(), raw)), name)
		}
	})

	t.Run("invalid requests", func(t *testing.T) {
		svc := newService(t)
		for _, ttl := range []*durationpb.Duration{nil, durationpb.New(0), durationpb.New(-time.Minute)} {
			_, err := svc.CreateToken(t.Context(), connect.NewRequest(&v1alpha1.CreateTokenRequest{TTL: ttl}))
			assert.Equal(t, codes.InvalidArgument, status.Code(err), "ttl %v", ttl)
		}
		_, err := svc.DeleteToken(t.Context(), connect.NewRequest(&v1alpha1.DeleteTokenRequest{}))
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})
}
