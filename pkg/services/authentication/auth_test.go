package authentication

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/cockroachdb/pebble/v2"
	"github.com/cockroachdb/pebble/v2/vfs"
	"github.com/go-jose/go-jose/v4"
	"github.com/gorilla/mux"
	"github.com/grafana/dskit/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/otelfleet/otelfleet/pkg/api/auth/v1alpha1"
	bootstrapv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/bootstrap/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/auth/session"
	"github.com/otelfleet/otelfleet/pkg/config"
	otelfleetsvc "github.com/otelfleet/otelfleet/pkg/services"
	otelpebble "github.com/otelfleet/otelfleet/pkg/storage/kv/driver/pebble"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/storage/object/driver/basekv"
	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
)

type noopTracers struct{}

func (noopTracers) Provider(serviceutil.Module) trace.TracerProvider {
	return noop.NewTracerProvider()
}

type fakeIDP struct {
	*httptest.Server
	key *rsa.PrivateKey
	ttl time.Duration

	endSessionPath string
}

func newFakeIDP(t *testing.T) *fakeIDP {
	t.Helper()
	return newFakeIDPWithEndSession(t, "")
}

func newFakeIDPWithEndSession(t *testing.T, endSessionPath string) *fakeIDP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	idp := &fakeIDP{key: key, ttl: time.Hour, endSessionPath: endSessionPath}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		doc := map[string]any{
			"issuer":                                idp.URL,
			"authorization_endpoint":                idp.URL + "/authorize",
			"token_endpoint":                        idp.URL + "/token",
			"jwks_uri":                              idp.URL + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		}
		if idp.endSessionPath != "" {
			doc["end_session_endpoint"] = idp.URL + idp.endSessionPath
		}
		_ = json.NewEncoder(w).Encode(doc)
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: &key.PublicKey, KeyID: "foo", Algorithm: "RS256", Use: "sig"},
		}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "access",
			"token_type":   "Bearer",
			"id_token":     idp.idToken(t),
		})
	})
	idp.Server = httptest.NewServer(mux)
	t.Cleanup(idp.Close)
	return idp
}

func (i *fakeIDP) idToken(t *testing.T) string {
	t.Helper()
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: i.key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "foo"),
	)
	require.NoError(t, err)
	payload, err := json.Marshal(map[string]any{
		"iss":   i.URL,
		"sub":   "foo",
		"aud":   []string{"client"},
		"iat":   time.Now().Unix(),
		"exp":   time.Now().Add(i.ttl).Unix(),
		"name":  "Foo Bar",
		"email": "foo@example.com",
	})
	require.NoError(t, err)
	obj, err := signer.Sign(payload)
	require.NoError(t, err)
	token, err := obj.CompactSerialize()
	require.NoError(t, err)
	return token
}

const gatewayHost = "gateway.example.com"

var gatewayURL = &url.URL{Scheme: "https", Host: gatewayHost}

func newSchema(t *testing.T) object.TypeURLStore {
	t.Helper()
	db, err := pebble.Open("", &pebble.Options{FS: vfs.NewMem()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return basekv.NewTypeURLStore(otelpebble.NewKVBroker(db).KeyValue("test"))
}

func newTokenStore(t *testing.T) object.KeyValue[*bootstrapv1alpha1.BootstrapToken] {
	t.Helper()
	return object.NewKeyValueAdapter[*bootstrapv1alpha1.BootstrapToken](newSchema(t))
}

func newSessionStore(t *testing.T) *session.Store {
	t.Helper()
	schema := newSchema(t)
	return session.NewStore(
		object.NewKeyValueAdapter[*v1alpha1.User](schema),
		object.NewKeyValueAdapter[*v1alpha1.Session](schema),
	)
}

func newRouter(t *testing.T, svc *AuthService) *mux.Router {
	t.Helper()
	router := mux.NewRouter()
	inst := otelfleetsvc.NewHTTPInstrumentation(router, slog.Default(), noopTracers{})
	inst.Authenticate = svc.Authenticate
	svc.ConfigureHTTP(inst.ForService(serviceutil.Authenticate))
	return router
}

func newAuthConfig(idp *fakeIDP) *config.OIDCConfig {
	cfg := &config.OIDCConfig{
		IDPIssuer:       idp.URL,
		IDPClientID:     "client",
		IDPClientSecret: "secret",
	}
	cfg.Sanitize()
	return cfg
}

func newEnabledService(t *testing.T, idp *fakeIDP) *AuthService {
	t.Helper()
	svc := NewAuthService(gatewayURL, newAuthConfig(idp), newSessionStore(t), newTokenStore(t))
	require.NoError(t, services.StartAndAwaitRunning(t.Context(), svc))
	t.Cleanup(func() { require.NoError(t, services.StopAndAwaitTerminated(context.Background(), svc)) })
	return svc
}

func serve(router http.Handler, method, target string, cookies []*http.Cookie, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for k, v := range header {
		req.Header[k] = v
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func cookiesByName(rec *httptest.ResponseRecorder) map[string]*http.Cookie {
	out := map[string]*http.Cookie{}
	for _, c := range rec.Result().Cookies() {
		out[c.Name] = c
	}
	return out
}

func login(t *testing.T, router http.Handler, returnTo string) (callbackQuery string, loginCookies []*http.Cookie) {
	t.Helper()
	rec := serve(router, http.MethodGet, "/auth/login?return_to="+url.QueryEscape(returnTo), nil, nil)
	require.Equal(t, http.StatusFound, rec.Code)
	location, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	assert.NotEmpty(t, location.Query().Get("code_challenge"))
	assert.Equal(t, "S256", location.Query().Get("code_challenge_method"))
	return "state=" + url.QueryEscape(location.Query().Get("state")) + "&code=foo", rec.Result().Cookies()
}

func signIn(t *testing.T, router http.Handler, returnTo string) *http.Cookie {
	t.Helper()
	query, cookies := login(t, router, returnTo)
	rec := serve(router, http.MethodGet, "/auth/callback?"+query, cookies, nil)
	require.Equal(t, http.StatusSeeOther, rec.Code)
	sessionCookie := cookiesByName(rec)[sessionCookieName]
	require.NotNil(t, sessionCookie)
	return sessionCookie
}

func TestAuthServiceLogin(t *testing.T) {
	t.Parallel()
	idp := newFakeIDP(t)

	t.Run("callback sets the session cookie and redirects to return_to", func(t *testing.T) {
		router := newRouter(t, newEnabledService(t, idp))
		query, cookies := login(t, router, "/ui/foo?bar=baz")

		rec := serve(router, http.MethodGet, "/auth/callback?"+query, cookies, nil)
		assert.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "/ui/foo?bar=baz", rec.Header().Get("Location"))
		sessionCookie := cookiesByName(rec)[sessionCookieName]
		require.NotNil(t, sessionCookie)
		assert.True(t, sessionCookie.Secure)
		assert.True(t, sessionCookie.HttpOnly)
		assert.Equal(t, http.SameSiteLaxMode, sessionCookie.SameSite)
	})

	t.Run("non-local return_to falls back to root", func(t *testing.T) {
		router := newRouter(t, newEnabledService(t, idp))
		query, cookies := login(t, router, "https://evil.example.com/")

		rec := serve(router, http.MethodGet, "/auth/callback?"+query, cookies, nil)
		assert.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "/", rec.Header().Get("Location"))
	})

	t.Run("expired identity is rejected", func(t *testing.T) {
		expired := newFakeIDP(t)
		expired.ttl = 0
		router := newRouter(t, newEnabledService(t, expired))
		query, cookies := login(t, router, "/")

		rec := serve(router, http.MethodGet, "/auth/callback?"+query, cookies, nil)
		assert.GreaterOrEqual(t, rec.Code, http.StatusBadRequest)
		assert.Contains(t, rec.Body.String(), "token has expired")
		assert.Nil(t, cookiesByName(rec)[sessionCookieName])
	})

	t.Run("mismatched state is rejected", func(t *testing.T) {
		router := newRouter(t, newEnabledService(t, idp))
		_, cookies := login(t, router, "/")

		rec := serve(router, http.MethodGet, "/auth/callback?state=other&code=foo", cookies, nil)
		assert.GreaterOrEqual(t, rec.Code, http.StatusBadRequest)
		assert.Nil(t, cookiesByName(rec)[sessionCookieName])
	})
}

func TestAuthServiceSession(t *testing.T) {
	t.Parallel()
	idp := newFakeIDP(t)

	t.Run("authenticate, me, origin and logout", func(t *testing.T) {
		svc := newEnabledService(t, idp)
		router := newRouter(t, svc)
		sessionCookie := signIn(t, router, "/")
		cookies := []*http.Cookie{sessionCookie}

		req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
		req.AddCookie(sessionCookie)
		require.NoError(t, svc.Authenticate(t.Context(), req))
		sess, err := svc.lookup(t.Context(), req)
		require.NoError(t, err)

		rec := serve(router, http.MethodGet, "/auth/me", cookies, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		var me map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &me))
		assert.Equal(t, map[string]any{
			"enabled": true,
			"id":      sess.GetUserId(),
			"name":    "Foo Bar",
			"email":   "foo@example.com",
		}, me)

		rec = serve(router, http.MethodPost, "/auth/logout", cookies, nil)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		rec = serve(router, http.MethodPost, "/auth/logout", cookies, http.Header{"Origin": {"https://evil.example.com"}})
		assert.Equal(t, http.StatusForbidden, rec.Code)

		post := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
		post.AddCookie(sessionCookie)
		err = svc.Authenticate(t.Context(), post)
		assert.Equal(t, codes.PermissionDenied, status.Code(err))

		rec = serve(router, http.MethodPost, "/auth/logout", cookies, http.Header{"Origin": {gatewayURL.String()}})
		require.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "https://gateway.example.com/auth/signed-out", rec.Header().Get("Location"))

		err = svc.Authenticate(t.Context(), req)
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
		rec = serve(router, http.MethodGet, "/auth/me", cookies, nil)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("logout redirects through the idp end session endpoint", func(t *testing.T) {
		idp := newFakeIDPWithEndSession(t, "/logout")
		svc := newEnabledService(t, idp)
		router := newRouter(t, svc)
		sessionCookie := signIn(t, router, "/")
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(sessionCookie)
		sess, err := svc.lookup(t.Context(), req)
		require.NoError(t, err)

		rec := serve(router, http.MethodPost, "/auth/logout", []*http.Cookie{sessionCookie}, http.Header{"Origin": {gatewayURL.String()}})
		require.Equal(t, http.StatusSeeOther, rec.Code)
		logoutURL, err := url.Parse(rec.Header().Get("Location"))
		require.NoError(t, err)
		idpURL, err := url.Parse(idp.URL)
		require.NoError(t, err)
		assert.Equal(t, idpURL.Scheme, logoutURL.Scheme)
		assert.Equal(t, idpURL.Host, logoutURL.Host)
		assert.Equal(t, "/logout", logoutURL.Path)
		assert.Equal(t, sess.GetIdToken(), logoutURL.Query().Get("id_token_hint"))
		assert.Equal(t, "https://gateway.example.com/auth/signed-out", logoutURL.Query().Get("post_logout_redirect_uri"))
		assert.Equal(t, "client", logoutURL.Query().Get("client_id"))

		err = svc.Authenticate(t.Context(), req)
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
	})

	t.Run("logout without an end session endpoint redirects to signed-out", func(t *testing.T) {
		svc := newEnabledService(t, newFakeIDP(t))
		router := newRouter(t, svc)
		sessionCookie := signIn(t, router, "/")

		rec := serve(router, http.MethodPost, "/auth/logout", []*http.Cookie{sessionCookie}, http.Header{"Origin": {gatewayURL.String()}})
		require.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "https://gateway.example.com/auth/signed-out", rec.Header().Get("Location"))
		assert.Equal(t, -1, cookiesByName(rec)[sessionCookieName].MaxAge)
	})

	t.Run("logout with an unparseable end session endpoint redirects to signed-out", func(t *testing.T) {
		svc := newEnabledService(t, newFakeIDPWithEndSession(t, "/%zz"))
		router := newRouter(t, svc)
		sessionCookie := signIn(t, router, "/")

		rec := serve(router, http.MethodPost, "/auth/logout", []*http.Cookie{sessionCookie}, http.Header{"Origin": {gatewayURL.String()}})
		require.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "https://gateway.example.com/auth/signed-out", rec.Header().Get("Location"))
	})

	t.Run("no cookie is unauthenticated", func(t *testing.T) {
		svc := newEnabledService(t, idp)
		err := svc.Authenticate(t.Context(), httptest.NewRequest(http.MethodGet, "/", nil))
		assert.Equal(t, codes.Unauthenticated, status.Code(err))
	})
}

func TestAuthServiceDisabled(t *testing.T) {
	t.Parallel()
	svc := NewAuthService(gatewayURL, nil, newSessionStore(t), newTokenStore(t))
	require.NoError(t, services.StartAndAwaitRunning(t.Context(), svc))
	t.Cleanup(func() { require.NoError(t, services.StopAndAwaitTerminated(context.Background(), svc)) })
	router := newRouter(t, svc)

	require.NoError(t, svc.Authenticate(t.Context(), httptest.NewRequest(http.MethodGet, "/", nil)))

	rec := serve(router, http.MethodGet, "/auth/me", nil, nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"enabled": false}`, rec.Body.String())

	rec = serve(router, http.MethodGet, "/auth/login", nil, nil)
	assert.Equal(t, http.StatusNotFound, rec.Code)

	rec = serve(router, http.MethodPost, "/auth/logout", nil, nil)
	require.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "https://gateway.example.com/auth/signed-out", rec.Header().Get("Location"))
}

func TestAuthServiceStart(t *testing.T) {
	t.Parallel()
	t.Run("discovery failure fails start", func(t *testing.T) {
		noDiscovery := httptest.NewServer(http.NotFoundHandler())
		t.Cleanup(noDiscovery.Close)
		cfg := newAuthConfig(&fakeIDP{Server: noDiscovery})
		svc := NewAuthService(gatewayURL, cfg, newSessionStore(t), newTokenStore(t))

		assert.Error(t, services.StartAndAwaitRunning(t.Context(), svc))
		assert.Equal(t, services.Failed, svc.State())
	})

	t.Run("configured service that has not started fails closed", func(t *testing.T) {
		svc := NewAuthService(gatewayURL, newAuthConfig(newFakeIDP(t)), newSessionStore(t), newTokenStore(t))
		router := newRouter(t, svc)

		err := svc.Authenticate(t.Context(), httptest.NewRequest(http.MethodGet, "/", nil))
		assert.Equal(t, codes.Unavailable, status.Code(err))

		assert.Equal(t, http.StatusServiceUnavailable, serve(router, http.MethodGet, "/auth/login", nil, nil).Code)
		assert.Equal(t, http.StatusServiceUnavailable, serve(router, http.MethodGet, "/auth/callback", nil, nil).Code)
		assert.Equal(t, http.StatusServiceUnavailable, serve(router, http.MethodGet, "/auth/me", nil, nil).Code)
		assert.GreaterOrEqual(t, serve(router, http.MethodPost, "/auth/logout", nil, http.Header{"Origin": {gatewayURL.String()}}).Code, http.StatusBadRequest)
	})
}
