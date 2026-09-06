package authorization

import (
	"context"
	"net/http"

	"github.com/grafana/dskit/services"
	"github.com/otelfleet/otelfleet/pkg/auth/oidc"
	otelfleetsvc "github.com/otelfleet/otelfleet/pkg/services"
)

type AuthService struct {
	services.Service

	p *oidc.Provider
}

func NewAuthService(p *oidc.Provider) *AuthService {
	a := &AuthService{
		p: p,
	}

	basic := services.NewBasicService(a.start, a.running, a.stopping)
	a.Service = basic

	return a
}

func (a *AuthService) start(ctx context.Context) error {
	return nil
}

func (a *AuthService) running(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (a *AuthService) ConfigureHTTP(reg otelfleetsvc.HTTPRegistrar) {
	reg.HandleFunc("/auth/login", a.login)
	reg.HandleFunc("/auth/callback", a.callback)
	reg.HandleFunc("/auth/logout", a.logout)
}

func (a *AuthService) stopping(_ error) error {
	return nil
}

func (a *AuthService) login(w http.ResponseWriter, r *http.Request) {
	if a.p == nil {
		// could do basic auth with USER PASSWORD env as a quickstart
		// will implement this later
		panic("implement me")
	}
}

func (a *AuthService) callback(w http.ResponseWriter, r *http.Request) {
	if a.p == nil {
		// could do basic auth with USER PASSWORD env as a quickstart
		// will implement this later
		panic("implement me")
	}
}

func (a *AuthService) logout(w http.ResponseWriter, r *http.Request) {
	if a.p == nil {
		// could do basic auth with USER PASSWORD env as a quickstart
		// will implement this later
		panic("implement me")
	}
}
