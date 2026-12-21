package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type OIDCConfig struct {
	IssuerURL   string
	DisplayName string
	AllowHTTP   bool
}

type oidcProvider struct {
	provider               *oidc.Provider
	verifier               *oidc.IDTokenVerifier
	client                 *http.Client
	endpoint               oauth2.Endpoint
	issuer, clientID, name string
	logoutEndpoint         *url.URL
}

func OIDCUserID(issuer, subject string) string {
	hash := sha256.Sum256([]byte(issuer + "\x00" + subject))
	return "oidc:" + hex.EncodeToString(hash[:])
}

func parseOIDCURL(raw string, allowHTTP bool) *url.URL {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "#\\ ") || strings.HasSuffix(u.Host, ":") {
		return nil
	}
	if u.Port() != "" {
		if port, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || port == 0 {
			return nil
		}
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil && (strings.HasPrefix(u.Host, "[") || strings.Contains(u.Hostname(), ":")) {
		return nil
	}
	loopback := u.Hostname() == "localhost" || ip.IsLoopback()
	if u.Scheme != "https" && !(u.Scheme == "http" && (allowHTTP || loopback)) {
		return nil
	}
	return u
}

func NewOIDCProvider(ctx context.Context, config OIDCConfig, clientID string) (Provider, error) {
	issuer := parseOIDCURL(config.IssuerURL, config.AllowHTTP)
	if issuer == nil || issuer.RawQuery != "" || issuer.ForceQuery {
		return nil, errors.New("OIDC issuer must be an absolute HTTPS URL without query or fragment; HTTP requires loopback or explicit opt-in")
	}
	if clientID == "" {
		return nil, errors.New("OIDC client ID is required")
	}
	supplied, _ := ctx.Value(oauth2.HTTPClient).(*http.Client)
	client := providerHTTPClient(supplied)
	if transport, ok := client.Transport.(*http.Transport); ok && transport.TLSClientConfig != nil && transport.TLSClientConfig.InsecureSkipVerify {
		return nil, errors.New("OIDC requires TLS certificate verification")
	}
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, client), config.IssuerURL)
	if err != nil {
		return nil, errors.New("OIDC discovery failed; check issuer URL, reachability and TLS trust")
	}
	var metadata struct {
		Issuer      string          `json:"issuer"`
		JWKSURL     string          `json:"jwks_uri"`
		EndSession  string          `json:"end_session_endpoint"`
		UserInfo    json.RawMessage `json:"userinfo_endpoint"`
		AuthMethods json.RawMessage `json:"token_endpoint_auth_methods_supported"`
	}
	if provider.Claims(&metadata) != nil || metadata.Issuer != config.IssuerURL {
		return nil, errors.New("invalid OIDC discovery document")
	}
	endpoint := provider.Endpoint()
	urls := []string{endpoint.AuthURL, endpoint.TokenURL, metadata.JWKSURL}
	if metadata.UserInfo != nil {
		urls = append(urls, provider.UserInfoEndpoint())
	}
	for _, raw := range urls {
		u := parseOIDCURL(raw, config.AllowHTTP)
		if u == nil || issuer.Scheme == "https" && u.Scheme != "https" {
			return nil, errors.New("OIDC discovery contains a missing or insecure endpoint")
		}
	}
	// Only send the verified ID token back to the issuer's own origin.
	var logoutEndpoint *url.URL
	if metadata.EndSession != "" {
		u := parseOIDCURL(metadata.EndSession, config.AllowHTTP)
		// Unsupported optional endpoints must not break an existing login.
		if u != nil && u.Scheme == issuer.Scheme && strings.EqualFold(u.Host, issuer.Host) && u.RawQuery == "" && !u.ForceQuery {
			if !strings.ContainsAny(u.Host, ";,'*") {
				logoutEndpoint = u
			}
		}
	}
	var methods []string
	if metadata.AuthMethods != nil && json.Unmarshal(metadata.AuthMethods, &methods) != nil {
		return nil, errors.New("invalid OIDC token authentication methods")
	}
	switch {
	case metadata.AuthMethods == nil || slices.Contains(methods, "client_secret_basic"):
		endpoint.AuthStyle = oauth2.AuthStyleInHeader
	case slices.Contains(methods, "client_secret_post"):
		endpoint.AuthStyle = oauth2.AuthStyleInParams
	default:
		return nil, errors.New("OIDC provider must support client_secret_basic or client_secret_post")
	}
	name := strings.TrimSpace(config.DisplayName)
	if name == "" {
		name = "OpenID Connect"
	}
	return &oidcProvider{
		provider: provider, verifier: provider.Verifier(&oidc.Config{ClientID: clientID}),
		client: client, endpoint: endpoint, issuer: config.IssuerURL, clientID: clientID, name: name, logoutEndpoint: logoutEndpoint,
	}, nil
}

func (p *oidcProvider) Name() string              { return p.name }
func (*oidcProvider) LoginPath() string           { return "/auth/oidc/login" }
func (p *oidcProvider) Endpoint() oauth2.Endpoint { return p.endpoint }
func (*oidcProvider) Scopes() []string            { return []string{oidc.ScopeOpenID, oidc.ScopeProfile} }
func (*oidcProvider) User(context.Context, *http.Client) (User, error) {
	return User{}, errors.New("OIDC requires a token and expected nonce")
}

// RP-Initiated Logout uses a browser POST so Keycloak can clear the SSO
// cookie without putting the ID token in URLs, history or redirect logs.
var logoutForm = template.Must(template.New("logout").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><title>Signing out</title>
<form method="post" action="{{.Endpoint}}">
<input type="hidden" name="client_id" value="{{.ClientID}}">
<input type="hidden" name="id_token_hint" value="{{.Hint}}">
<input type="hidden" name="post_logout_redirect_uri" value="{{.ReturnURL}}">
<button type="submit">Finish signing out</button>
</form>
<script nonce="{{.Nonce}}">document.forms[0].submit()</script></html>`))

func (p *oidcProvider) logout(w http.ResponseWriter, hint, returnURL string) {
	nonce := rand.Text()
	endpoint := p.logoutEndpoint
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; script-src 'nonce-"+nonce+"'; form-action 'self' "+endpoint.Scheme+"://"+endpoint.Host)
	logoutForm.Execute(w, struct{ Endpoint, ClientID, Hint, ReturnURL, Nonce string }{
		endpoint.String(), p.clientID, hint, returnURL, nonce,
	})
}

type oidcProfile struct {
	Name     string `json:"name"`
	Username string `json:"preferred_username"`
}

func (p oidcProfile) displayName() string {
	if name := strings.TrimSpace(p.Name); name != "" {
		return name
	}
	return strings.TrimSpace(p.Username)
}

func (p *oidcProvider) UserFromToken(ctx context.Context, token *oauth2.Token, nonce string) (User, error) {
	if token == nil || token.AccessToken == "" || nonce == "" {
		return User{}, errors.New("missing OIDC token or nonce")
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := p.verifier.Verify(ctx, raw)
	if err != nil || id.Issuer != p.issuer || id.Subject == "" || len(id.Subject) > 255 || id.IssuedAt.IsZero() || id.IssuedAt.After(time.Now().Add(5*time.Minute)) {
		return User{}, errors.New("invalid OIDC identity")
	}
	if subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(nonce)) != 1 {
		return User{}, errors.New("OIDC nonce mismatch")
	}
	var claims struct {
		oidcProfile
		AuthorizedParty json.RawMessage `json:"azp"`
		AccessTokenHash json.RawMessage `json:"at_hash"`
	}
	if id.Claims(&claims) != nil {
		return User{}, errors.New("invalid OIDC claims")
	}
	if claims.AuthorizedParty != nil || len(id.Audience) > 1 {
		var party string
		if json.Unmarshal(claims.AuthorizedParty, &party) != nil || party != p.clientID {
			return User{}, errors.New("invalid OIDC authorized party")
		}
	}
	if claims.AccessTokenHash != nil && id.VerifyAccessToken(token.AccessToken) != nil {
		return User{}, errors.New("invalid OIDC access token hash")
	}
	name := claims.displayName()
	if name == "" && p.provider.UserInfoEndpoint() != "" {
		info, err := p.provider.UserInfo(oidc.ClientContext(ctx, p.client), oauth2.StaticTokenSource(token))
		var profile struct {
			oidcProfile
			Error json.RawMessage `json:"error"`
		}
		if err != nil || info.Subject != id.Subject || info.Claims(&profile) != nil || profile.Error != nil {
			return User{}, errors.New("invalid OIDC UserInfo response")
		}
		name = profile.displayName()
	}
	if name == "" {
		name = id.Subject
	}
	return User{ID: OIDCUserID(p.issuer, id.Subject), Name: name}, nil
}
