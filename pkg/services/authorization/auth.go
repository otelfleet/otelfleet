package authorization

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/grafana/dskit/services"
	"github.com/otelfleet/otelfleet/pkg/api/auth/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	"github.com/otelfleet/otelfleet/pkg/auth/session"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/logutil"
	otelfleetsvc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/zitadel/oidc/v3/pkg/client/rp"
	httphelper "github.com/zitadel/oidc/v3/pkg/http"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"golang.org/x/oauth2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	sessionCookieName  = "__Host-otelfleet-session"
	returnToCookieName = "__Host-otelfleet-return-to"
	maxSessionLifetime = 8 * time.Hour
	loginCookieMaxAge  = 10 * time.Minute
)

func NewRelyingParty(ctx context.Context, cfg *config.AuthConfig, callbackURL string) (rp.RelyingParty, error) {
	hashKey := make([]byte, 32)
	encryptKey := make([]byte, 32)
	if _, err := rand.Read(hashKey); err != nil {
		return nil, fmt.Errorf("generating cookie hash key: %w", err)
	}
	if _, err := rand.Read(encryptKey); err != nil {
		return nil, fmt.Errorf("generating cookie encryption key: %w", err)
	}
	return rp.NewRelyingPartyOIDC(
		ctx, cfg.IdPIssuer, cfg.IdPClientID, cfg.IdPClientSecret, callbackURL, cfg.IdPScopes,
		rp.WithPKCE(httphelper.NewCookieHandler(hashKey, encryptKey)),
	)
}

type AuthService struct {
	services.Service
	gateway  *url.URL
	party    rp.RelyingParty
	sessions *session.Store
}

func NewAuthService(gateway *url.URL, party rp.RelyingParty, sessions *session.Store) *AuthService {
	a := &AuthService{gateway: gateway, party: party, sessions: sessions}
	a.Service = services.NewBasicService(nil, a.running, nil)
	return a
}

func (a *AuthService) running(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (a *AuthService) ConfigureHTTP(reg otelfleetsvc.HTTPRegistrar) {
	reg.HandleFunc("/auth/login", a.login).Methods(http.MethodGet)
	reg.HandleFunc("/auth/callback", a.callback).Methods(http.MethodGet)
	reg.HandleFunc("/auth/me", a.me).Methods(http.MethodGet)
	reg.HandleFunc("/auth/signed-out", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><title>OtelFleet</title><p>You are signed out.</p><a href="/auth/login">Sign in</a>`))
	}).Methods(http.MethodGet)
	reg.WithAuth(otelfleetsvc.AuthPolicy{Authenticator: a}).HandleFunc("/auth/logout", a.logout).Methods(http.MethodPost)
}

func (a *AuthService) AuthenticateRequest(ctx context.Context, r *http.Request) (authenticator.Connection, error) {
	if a.party == nil {
		return authenticator.Connection{Method: authenticator.AuthMethodNone}, nil
	}
	sess, err := a.lookup(ctx, r)
	if err != nil {
		return authenticator.Connection{}, err
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead || strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		origin, err := url.Parse(r.Header.Get("Origin"))
		if err != nil || origin.Scheme != a.gateway.Scheme || origin.Host != a.gateway.Host {
			return authenticator.Connection{}, status.Error(codes.PermissionDenied, "invalid request origin")
		}
	}
	return authenticator.Connection{PrincipalID: sess.GetUserId(), Method: authenticator.AuthMethodSession}, nil
}

func (a *AuthService) lookup(ctx context.Context, r *http.Request) (*v1alpha1.Session, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "login required")
	}
	sess, err := a.sessions.Lookup(ctx, cookie.Value)
	if errors.Is(err, session.ErrNoSession) {
		return nil, status.Error(codes.Unauthenticated, "login required")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "could not load session")
	}
	return sess, nil
}

func returnPath(value string) string {
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\\r\n") || strings.HasPrefix(u.Path, "/auth/") {
		return "/"
	}
	return u.String()
}

func hostCookie(name, value string) *http.Cookie {
	return &http.Cookie{Name: name, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func (a *AuthService) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.party == nil {
		http.Error(w, "OIDC is disabled", http.StatusNotFound)
		return
	}
	returnTo := hostCookie(returnToCookieName, returnPath(r.URL.Query().Get("return_to")))
	returnTo.MaxAge = int(loginCookieMaxAge.Seconds())
	http.SetCookie(w, returnTo)
	rp.AuthURLHandler(oauth2.GenerateVerifier, a.party)(w, r)
}

func (a *AuthService) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if a.party == nil {
		http.Error(w, "OIDC is disabled", http.StatusNotFound)
		return
	}
	rp.CodeExchangeHandler(rp.CodeExchangeCallback[*oidc.IDTokenClaims](a.createSession), a.party)(w, r)
}

func (a *AuthService) createSession(w http.ResponseWriter, r *http.Request, tokens *oidc.Tokens[*oidc.IDTokenClaims], _ string, _ rp.RelyingParty) {
	claims := tokens.IDTokenClaims
	expiry := time.Now().Add(maxSessionLifetime)
	if idExpiry := claims.Expiration.AsTime(); idExpiry.Before(expiry) {
		expiry = idExpiry
	}
	if !expiry.After(time.Now()) {
		http.Error(w, "identity has expired", http.StatusUnauthorized)
		return
	}
	user := &v1alpha1.User{Issuer: claims.Issuer, Subject: claims.Subject, Name: claims.Name, Email: claims.Email}
	token, err := a.sessions.Create(r.Context(), user, tokens.IDToken, expiry)
	if err != nil {
		logutil.FromContext(r.Context()).With("err", err).Error("could not save session")
		http.Error(w, "could not save session", http.StatusInternalServerError)
		return
	}
	cookie := hostCookie(sessionCookieName, token)
	cookie.Expires = expiry
	http.SetCookie(w, cookie)

	returnTo := "/"
	if c, err := r.Cookie(returnToCookieName); err == nil {
		returnTo = returnPath(c.Value)
	}
	cleared := hostCookie(returnToCookieName, "")
	cleared.MaxAge = -1
	http.SetCookie(w, cleared)
	http.Redirect(w, r, returnTo, http.StatusSeeOther)
}

func (a *AuthService) me(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if a.party == nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"enabled": false})
		return
	}
	sess, err := a.lookup(r.Context(), r)
	if err != nil {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	user, err := a.sessions.User(r.Context(), sess.GetUserId())
	if err != nil {
		logutil.FromContext(r.Context()).With("err", err).Error("could not load session user")
		http.Error(w, "could not load user", http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"enabled": true, "id": user.GetId(), "name": user.GetName(), "email": user.GetEmail()})
}

func (a *AuthService) logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.party != nil {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			http.Error(w, "login required", http.StatusUnauthorized)
			return
		}
		if err := a.sessions.Delete(r.Context(), cookie.Value); err != nil {
			http.Error(w, "could not end session", http.StatusInternalServerError)
			return
		}
		cleared := hostCookie(sessionCookieName, "")
		cleared.MaxAge = -1
		http.SetCookie(w, cleared)
	}
	w.WriteHeader(http.StatusNoContent)
}
