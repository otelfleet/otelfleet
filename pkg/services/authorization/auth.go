package authorization

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/grafana/dskit/services"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	"github.com/otelfleet/otelfleet/pkg/auth/oidc"
	"github.com/otelfleet/otelfleet/pkg/logutil"
	otelfleetsvc "github.com/otelfleet/otelfleet/pkg/services"
	"golang.org/x/oauth2"
)

type loginTransaction struct {
	binding  string
	nonce    string
	verifier string
	returnTo string
	expires  time.Time
}

type AuthService struct {
	services.Service
	p            *oidc.Provider
	mu           sync.Mutex
	transactions map[string]loginTransaction
}

func NewAuthService(p *oidc.Provider) *AuthService {
	a := &AuthService{p: p, transactions: make(map[string]loginTransaction)}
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
	if a.p == nil {
		return authenticator.Connection{Method: authenticator.AuthMethodNone}, nil
	}
	return a.p.AuthenticateRequest(ctx, r)
}

func returnPath(value string) string {
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\\r\n") || strings.HasPrefix(u.Path, "/auth/") {
		return "/"
	}
	return u.String()
}

func transactionCookie(state, binding string) *http.Cookie {
	return &http.Cookie{Name: "__Host-otelfleet-login-" + state, Value: binding, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 600}
}

func (a *AuthService) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.p == nil {
		http.Error(w, "OIDC is disabled", http.StatusNotFound)
		return
	}
	state := oauth2.GenerateVerifier()
	transaction := loginTransaction{
		binding: oauth2.GenerateVerifier(), nonce: oauth2.GenerateVerifier(), verifier: oauth2.GenerateVerifier(),
		returnTo: returnPath(r.URL.Query().Get("return_to")), expires: time.Now().Add(10 * time.Minute),
	}
	a.mu.Lock()
	for key, pending := range a.transactions {
		if !pending.expires.After(time.Now()) {
			delete(a.transactions, key)
		}
	}
	if len(a.transactions) >= 1024 {
		a.mu.Unlock()
		http.Error(w, "too many pending logins", http.StatusServiceUnavailable)
		return
	}
	a.transactions[state] = transaction
	a.mu.Unlock()
	http.SetCookie(w, transactionCookie(state, transaction.binding))
	if err := a.p.SignIn(r.Context(), w, r, state, transaction.nonce, transaction.verifier); err != nil {
		http.Error(w, "could not start login", http.StatusInternalServerError)
	}
}

func (a *AuthService) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if a.p == nil {
		http.Error(w, "OIDC is disabled", http.StatusNotFound)
		return
	}
	state := r.URL.Query().Get("state")
	cookie, err := r.Cookie("__Host-otelfleet-login-" + state)
	if err != nil {
		http.Error(w, "invalid login transaction", http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	transaction, ok := a.transactions[state]
	valid := ok && transaction.expires.After(time.Now()) && subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(transaction.binding)) == 1
	if valid {
		delete(a.transactions, state)
	}
	a.mu.Unlock()
	if !valid {
		http.Error(w, "invalid login transaction", http.StatusBadRequest)
		return
	}
	expired := transactionCookie(state, "")
	expired.MaxAge = -1
	http.SetCookie(w, expired)
	code := r.URL.Query().Get("code")
	if r.URL.Query().Get("error") != "" || code == "" {
		http.Error(w, "login was not completed", http.StatusBadRequest)
		return
	}
	user, err := a.p.Authenticate(r.Context(), code, transaction.verifier, transaction.nonce)
	if err != nil {
		logutil.FromContext(r.Context()).With("err", err).Error("authentication failed")
		http.Error(w, "authentication failed", http.StatusUnauthorized)
		return
	}
	session, err := a.p.CreateSession(r.Context(), user)
	if err != nil {
		logutil.FromContext(r.Context()).With("err", err).Error("could not save session")
		http.Error(w, "could not save session", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, session)
	http.Redirect(w, r, transaction.returnTo, http.StatusSeeOther)
}

func (a *AuthService) me(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if a.p == nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"enabled": false})
		return
	}
	user, err := a.p.SessionUser(r.Context(), r)
	if err != nil {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"enabled": true, "id": user.Id, "name": user.Name, "email": user.Email})
}

func (a *AuthService) logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.p != nil {
		if err := a.p.SignOut(w, r); err != nil {
			http.Error(w, "could not end session", http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
