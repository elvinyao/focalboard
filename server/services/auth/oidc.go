package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/mattermost/focalboard/server/services/config"
)

type OIDCFlow struct {
	state, nonce, verifier string
	oauth                  oauth2.Config
	idTokens               *oidc.IDTokenVerifier
}

var oidcHTTP = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func secureURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func StartOIDC(ctx context.Context, cfg *config.Configuration) (*OIDCFlow, string, error) {
	if !cfg.OIDCEnabled || !secureURL(cfg.OIDCIssuer) || !secureURL(cfg.ServerRoot) ||
		cfg.OIDCClientID == "" || cfg.OIDCClientSecret == "" {
		return nil, "", errors.New("invalid OIDC configuration")
	}
	ctx = oidc.ClientContext(ctx, oidcHTTP)
	provider, err := oidc.NewProvider(ctx, cfg.OIDCIssuer)
	if err != nil {
		return nil, "", err
	}
	endpoint := provider.Endpoint()
	var discovery struct {
		Keys string `json:"jwks_uri"`
	}
	if err := provider.Claims(&discovery); err != nil || !secureURL(discovery.Keys) ||
		!secureURL(endpoint.AuthURL) || !secureURL(endpoint.TokenURL) {
		return nil, "", errors.New("invalid OIDC endpoints")
	}
	flow := &OIDCFlow{
		state: oauth2.GenerateVerifier(), nonce: oauth2.GenerateVerifier(), verifier: oauth2.GenerateVerifier(),
		oauth: oauth2.Config{
			ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
			Endpoint: endpoint, Scopes: []string{oidc.ScopeOpenID, "email"},
			RedirectURL: strings.TrimRight(cfg.ServerRoot, "/") + "/login/oidc",
		},
		idTokens: provider.VerifierContext(ctx, &oidc.Config{ClientID: cfg.OIDCClientID}),
	}
	return flow, flow.oauth.AuthCodeURL(flow.state, oidc.Nonce(flow.nonce), oauth2.S256ChallengeOption(flow.verifier)), nil
}

func (f *OIDCFlow) Finish(ctx context.Context, state, code string) (Identity, error) {
	if code == "" || state != f.state {
		return Identity{}, errors.New("invalid OIDC response")
	}
	ctx = oidc.ClientContext(ctx, oidcHTTP)
	tokens, err := f.oauth.Exchange(ctx, code, oauth2.VerifierOption(f.verifier))
	if err != nil {
		return Identity{}, err
	}
	raw, _ := tokens.Extra("id_token").(string)
	token, err := f.idTokens.Verify(ctx, raw)
	if err != nil || token.Nonce != f.nonce || token.Subject == "" {
		return Identity{}, errors.New("invalid ID token")
	}
	var claims struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
		Party    string `json:"azp"`
	}
	if err := token.Claims(&claims); err != nil || !claims.Verified || !IsEmailValid(claims.Email) ||
		((len(token.Audience) > 1 || claims.Party != "") && claims.Party != f.oauth.ClientID) {
		return Identity{}, errors.New("invalid OIDC claims")
	}
	return Identity{Provider: "oidc", Issuer: token.Issuer, Subject: token.Subject, Email: claims.Email}, nil
}
