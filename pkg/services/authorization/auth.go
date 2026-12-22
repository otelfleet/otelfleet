package authorization

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/grafana/dskit/services"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	otelfleetsvc "github.com/otelfleet/otelfleet/pkg/services"
)

type AuthService struct {
	services.Service
}

func NewAuthService() *AuthService {
	a := &AuthService{}
	a.Service = services.NewBasicService(nil, a.running, nil)
	return a
}

func (a *AuthService) running(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (a *AuthService) ConfigureHTTP(reg otelfleetsvc.HTTPRegistrar) {
	reg.HandleFunc("/auth/login", a.disabled).Methods(http.MethodGet)
	reg.HandleFunc("/auth/callback", a.disabled).Methods(http.MethodGet)
	reg.HandleFunc("/auth/me", a.me).Methods(http.MethodGet)
	reg.HandleFunc("/auth/signed-out", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><title>OtelFleet</title><p>You are signed out.</p><a href="/auth/login">Sign in</a>`))
	}).Methods(http.MethodGet)
	reg.WithAuth(otelfleetsvc.AuthPolicy{Authenticator: a}).HandleFunc("/auth/logout", a.logout).Methods(http.MethodPost)
}

func (a *AuthService) AuthenticateRequest(ctx context.Context, r *http.Request) (authenticator.Connection, error) {
	return authenticator.Connection{Method: authenticator.AuthMethodNone}, nil
}

func (a *AuthService) disabled(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "OIDC is disabled", http.StatusNotFound)
}

func (a *AuthService) me(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"enabled": false})
}

func (a *AuthService) logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
