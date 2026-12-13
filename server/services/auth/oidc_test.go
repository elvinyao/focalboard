package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/mattermost/focalboard/server/services/config"
)

func TestOIDC(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	require.NoError(t, err)
	cfg := &config.Configuration{
		ServerRoot: "https://boards.example.org/root/", OIDCClientID: "boards", OIDCClientSecret: "test",
	}
	ctx := context.Background()
	_, _, err = StartOIDC(ctx, cfg)
	require.Error(t, err)
	cfg.OIDCEnabled = true

	mux := http.NewServeMux()
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	cfg.OIDCIssuer = server.URL
	original := oidcHTTP
	oidcHTTP = server.Client()
	defer func() { oidcHTTP = original }()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer": server.URL, "authorization_endpoint": server.URL + "/authorize",
			"token_endpoint": server.URL + "/token", "jwks_uri": server.URL + "/keys",
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public()}}})
	})
	flow, location, err := StartOIDC(ctx, cfg)
	require.NoError(t, err)
	redirect, err := url.Parse(location)
	require.NoError(t, err)
	q := redirect.Query()
	require.Equal(t, "https://boards.example.org/root/login/oidc", q.Get("redirect_uri"))
	require.Equal(t, "S256", q.Get("code_challenge_method"))
	require.NotEmpty(t, q.Get("nonce"))
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, q.Get("code_challenge"), oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")))
		claims := map[string]any{
			"iss": server.URL, "sub": "user", "aud": "boards", "exp": time.Now().Add(time.Minute).Unix(),
			"email": "test@example.org", "email_verified": true, "nonce": q.Get("nonce"),
		}
		switch r.FormValue("code") {
		case "unverified":
			claims["email_verified"] = false
		case "wrong nonce":
			claims["nonce"] = "wrong"
		case "wrong audience":
			claims["aud"] = "other"
		}
		token, signErr := jwt.Signed(signer).Claims(claims).Serialize()
		assert.NoError(t, signErr)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "test", "id_token": token})
	})
	_, err = flow.Finish(ctx, "wrong", "valid")
	require.Error(t, err)
	for _, code := range []string{"unverified", "wrong nonce", "wrong audience"} {
		_, err = flow.Finish(ctx, q.Get("state"), code)
		require.Error(t, err, code)
	}
	identity, err := flow.Finish(ctx, q.Get("state"), "valid")
	require.NoError(t, err)
	require.Equal(t, Identity{Provider: "oidc", Issuer: server.URL, Subject: "user", Email: "test@example.org"}, identity)
}
