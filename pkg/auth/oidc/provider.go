package oidc

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/coreos/go-oidc/v3/oidc"
	go_oidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/otelfleet/otelfleet/pkg/api/auth/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/util/mapsutil"
	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
	"github.com/otelfleet/otelfleet/pkg/util/traceutil"
	"go.opentelemetry.io/otel/codes"
	"golang.org/x/oauth2"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var defaultScopes = []string{go_oidc.ScopeOpenID, "profile", "email", "offline_access", "roles", "groups"}

type Provider struct {
	provider        *go_oidc.Provider
	oauthCfg        *oauth2.Config
	authCodeOptions map[string]string
	idpID           string

	users object.KeyValue[*v1alpha1.User]
}

func NewProvider(ctx context.Context, cfg *config.OauthConfig, users object.KeyValue[*v1alpha1.User]) (*Provider, error) {
	provider, err := go_oidc.NewProvider(ctx, cfg.ProviderURL)
	if err != nil {
		return nil, err
	}
	scopes := []string{}
	if len(cfg.Scopes) == 0 {
		scopes = defaultScopes
	} else {
		scopes = slices.Clone(cfg.Scopes)
		if !slices.Contains(scopes, go_oidc.ScopeOpenID) {
			scopes = append(scopes, go_oidc.ScopeOpenID)
		}
	}
	codeOpts := map[string]string{}
	maps.Copy(codeOpts, cfg.RequestParams)
	return &Provider{
		provider: provider,
		oauthCfg: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  cfg.RedirectURL,
			Scopes:       scopes,
		},
		authCodeOptions: codeOpts,
		idpID:           cfg.ProviderName,
		users:           users,
	}, nil
}

func (p *Provider) SignIn(ctx context.Context, w http.ResponseWriter, r *http.Request, state, nonce, verifier string) error {
	ctx, span := traceutil.Continue(ctx, "oidc.SignIn", serviceutil.Authenticate)
	defer span.End()
	opts := []oauth2.AuthCodeOption{}

	for k, v := range p.authCodeOptions {
		switch k {
		case "state", "nonce", "code_challenge", "code_challenge_method", "redirect_uri", "client_id", "response_type", "response_mode", "scope":
			continue
		}
		opts = append(opts, oauth2.SetAuthURLParam(k, v))
	}
	opts = append(opts, oauth2.S256ChallengeOption(verifier), go_oidc.Nonce(nonce), oauth2.SetAuthURLParam("response_mode", "query"))
	signInURL := p.oauthCfg.AuthCodeURL(state, opts...)
	http.Redirect(w, r, signInURL, http.StatusFound)
	return nil
}

func (p *Provider) Authenticate(ctx context.Context, code, verifier, nonce string) (*v1alpha1.User, error) {
	ctx, span := traceutil.Continue(ctx, "oidc.Authenticate", serviceutil.Authenticate)
	defer span.End()

	return p.authenticate(ctx, code, verifier, nonce)
}

func (p *Provider) authenticate(ctx context.Context, code, verifier, nonce string) (*v1alpha1.User, error) {
	token, err := exchange(ctx, p.oauthCfg, code, verifier)
	if err != nil {
		return nil, err
	}
	idToken, err := p.getIDToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if nonce == "" || idToken.Nonce != nonce {
		return nil, errors.New("oidc: nonce mismatch")
	}
	tokenClaims := map[string]any{}
	// hydrate `claims` using claims inside the returned `id_token`
	// https://openid.net/specs/openid-connect-core-1_0.html#TokenEndpoint
	if err := idToken.Claims(&tokenClaims); err != nil {
		return nil, fmt.Errorf("oidc: decoding claims: %w", err)
	}
	userClaims := map[string]any{}
	if err := p.UpdateUserInfo(ctx, token, userClaims); err != nil {
		return nil, fmt.Errorf("oidc: couldn't update user info: %w", err)
	}

	user, err := p.toUserInfo(idToken, token, tokenClaims, userClaims)
	if err != nil {
		return nil, fmt.Errorf("oidc: failed user info validation : %w", err)
	}

	return user, nil
}

func exchange(ctx context.Context, cfg *oauth2.Config, code, verifier string) (*oauth2.Token, error) {
	ctx, span := traceutil.Continue(ctx, "oidc.TokenExchange", serviceutil.Authenticate)
	defer span.End()
	// Exchange converts an authorization code into a token.
	oauth2Token, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		err := fmt.Errorf("oidc: token exchange failed: %w", err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	return oauth2Token, nil
}

func (p *Provider) toUserInfo(idToken *go_oidc.IDToken, t *oauth2.Token, tokenClaims, userClaims map[string]any) (*v1alpha1.User, error) {
	sub, ok := userClaims["sub"].(string)
	if !ok || sub == "" {
		return nil, fmt.Errorf("sub is required from user info response")
	}
	// https://openid.net/specs/openid-connect-core-1_0.html#UserInfoResponse
	if idToken.Subject != sub {
		return nil, fmt.Errorf("id token and user info subject mismatch")
	}

	maps.Copy(userClaims, tokenClaims)

	name, err := stringClaim(userClaims, "name")
	if err != nil {
		return nil, err
	}
	email, err := stringClaim(userClaims, "email")
	if err != nil {
		return nil, err
	}

	flatClaims := FlattenedClaims(mapsutil.Flatten(userClaims))
	pbClaims := flatClaims.ToPB()

	return &v1alpha1.User{
		Id:    fmt.Sprintf("%x", sha256.Sum256([]byte(idToken.Issuer+"\x00"+sub))),
		Name:  name,
		Email: email,
		IdToken: &v1alpha1.IDToken{
			Issuer:    idToken.Issuer,
			Subject:   idToken.Subject,
			ExpiresAt: timestamppb.New(idToken.Expiry),
			IssuedAt:  timestamppb.New(idToken.IssuedAt),
		},
		OauthToken: &v1alpha1.OAuthToken{
			AccessToken:  t.AccessToken,
			TokenType:    t.TokenType,
			ExpiresAt:    timestamppb.New(t.Expiry),
			RefreshToken: t.RefreshToken,
		},
		Audience: idToken.Audience,
		Claims:   pbClaims,
		IdpId:    p.idpID,
	}, nil
}

func (p *Provider) getIDToken(ctx context.Context, t *oauth2.Token) (*go_oidc.IDToken, error) {
	return p.verifyIDToken(ctx, getRawIDToken(t))
}

func (p *Provider) UpdateUserInfo(ctx context.Context, t *oauth2.Token, claims map[string]any) error {
	ctx, span := traceutil.Continue(ctx, "oidc.UpdateUserInfo", serviceutil.Authenticate)
	defer span.End()

	userInfo, err := p.getUserInfo(ctx, oauth2.StaticTokenSource(t))
	if err != nil {
		return fmt.Errorf("oidc: user info endpoint: %w", err)
	}
	if err := userInfo.Claims(&claims); err != nil {
		return fmt.Errorf("oidc: failed parsing user info endpoint claims: %w", err)
	}

	return nil
}

// getUserInfo gets the user info for OIDC. We wrap the underlying call because AWS Cognito chose to violate the spec
// and return data in an invalid format. By using our own custom http client, we're able to modify the response to
// make it compliant, and then the rest of the library works as expected.
func (p *Provider) getUserInfo(ctx context.Context, tokenSource oauth2.TokenSource) (*oidc.UserInfo, error) {
	originalClient := http.DefaultClient
	if c, ok := ctx.Value(oauth2.HTTPClient).(*http.Client); ok {
		originalClient = c
	}

	client := new(http.Client)
	*client = *originalClient
	client.Transport = &userInfoRoundTripper{underlying: client.Transport}

	ctx = context.WithValue(ctx, oauth2.HTTPClient, client)
	return p.provider.UserInfo(ctx, tokenSource)
}

// getRawIDToken returns the raw jwt payload for `id_token` from the oauth2 token
// returned following OIDC code flow.
//
// https://openid.net/specs/openid-connect-core-1_0.html#TokenResponse
func getRawIDToken(t *oauth2.Token) string {
	rawIDToken, _ := t.Extra("id_token").(string)
	return rawIDToken
}

func (p *Provider) verifyIDToken(ctx context.Context, rawIDToken string) (*go_oidc.IDToken, error) {
	if rawIDToken == "" {
		return nil, errors.New("missing id token")
	}

	v := p.provider.Verifier(&go_oidc.Config{
		ClientID: p.oauthCfg.ClientID,
	})

	token, err := v.Verify(ctx, rawIDToken)
	if err != nil {
		return nil, fmt.Errorf("error verifying token: %w", err)
	}
	return token, nil
}

func stringClaim(claims map[string]any, key string) (string, error) {
	value, ok := claims[key]
	if !ok {
		return "", nil
	}
	str, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("oidc: %s must be a string", key)
	}
	return str, nil
}
