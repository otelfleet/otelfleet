package oidc

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/otelfleet/otelfleet/pkg/api/auth/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	"golang.org/x/oauth2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const SessionCookie = "__Host-otelfleet-session"

func (p *Provider) CreateSession(ctx context.Context, user *v1alpha1.User) (*http.Cookie, error) {
	token := oauth2.GenerateVerifier()
	hash := sha256.Sum256([]byte(token))
	expiry := time.Now().Add(8 * time.Hour)
	if user.GetIdToken().GetExpiresAt().AsTime().Before(expiry) {
		expiry = user.GetIdToken().GetExpiresAt().AsTime()
	}
	if !expiry.After(time.Now()) {
		return nil, errors.New("oidc: identity has expired")
	}
	user.SessionTokenHash = hash[:]
	user.SessionExpiresAt = timestamppb.New(expiry)
	if err := p.users.Put(ctx, user.Id, user); err != nil {
		return nil, err
	}
	cookie := sessionCookie()
	cookie.Value = base64.RawURLEncoding.EncodeToString([]byte(user.Id)) + "." + token
	cookie.Expires = expiry
	return cookie, nil
}

func sessionCookie() *http.Cookie {
	return &http.Cookie{Name: SessionCookie, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func (p *Provider) SessionUser(ctx context.Context, r *http.Request) (*v1alpha1.User, error) {
	invalid := status.Error(codes.Unauthenticated, "login required")
	cookie, err := r.Cookie(SessionCookie)
	if err != nil {
		return nil, invalid
	}
	encodedID, token, ok := strings.Cut(cookie.Value, ".")
	if !ok || token == "" {
		return nil, invalid
	}
	id, err := base64.RawURLEncoding.DecodeString(encodedID)
	if err != nil {
		return nil, invalid
	}
	user, err := p.users.Get(ctx, string(id))
	if err != nil || user == nil {
		return nil, invalid
	}
	hash := sha256.Sum256([]byte(token))
	if subtle.ConstantTimeCompare(hash[:], user.SessionTokenHash) != 1 || !user.GetSessionExpiresAt().AsTime().After(time.Now()) {
		return nil, invalid
	}
	return user, nil
}

func (p *Provider) AuthenticateRequest(ctx context.Context, r *http.Request) (authenticator.Connection, error) {
	user, err := p.SessionUser(ctx, r)
	if err != nil {
		return authenticator.Connection{}, err
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead || strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		origin, err := url.Parse(r.Header.Get("Origin"))
		target, _ := url.Parse(p.oauthCfg.RedirectURL)
		if err != nil || origin.Scheme != target.Scheme || origin.Host != target.Host {
			return authenticator.Connection{}, status.Error(codes.PermissionDenied, "invalid request origin")
		}
	}
	return authenticator.Connection{PrincipalID: user.Id, Method: authenticator.AuthMethodSession}, nil
}

func (p *Provider) SignOut(w http.ResponseWriter, r *http.Request) error {
	user, err := p.SessionUser(r.Context(), r)
	if err != nil {
		return err
	}
	user.SessionTokenHash = nil
	user.SessionExpiresAt = nil
	user.OauthToken = nil
	if err := p.users.Put(r.Context(), user.Id, user); err != nil {
		return err
	}
	cookie := sessionCookie()
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
	return nil
}
