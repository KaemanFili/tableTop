package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"tableTop/main/internal/app/persistence"
	"tableTop/main/templates"
)

const stateCookie = "tabletop_oauth_state"
const stateLifetime = 10 * time.Minute

type loginAttempt struct {
	Expires  time.Time
	ReturnTo string
	Invite   string
	Nonce    string
	Verifier string
}
type loginData struct{ Error, LoginURL, ProviderName string }

func safeReturn(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || !strings.HasPrefix(raw, "/") || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/sessions/") || strings.ContainsAny(parsed.Path, "\\%\r\n\t") {
		return ""
	}
	for part := range strings.SplitSeq(parsed.Path, "/") {
		if part == "." || part == ".." {
			return ""
		}
	}
	clean := path.Clean(parsed.Path)
	if !strings.HasPrefix(clean, "/sessions/") {
		return ""
	}
	if strings.HasSuffix(parsed.Path, "/") {
		clean += "/"
	}
	parsed.Path, parsed.RawPath = clean, ""
	return parsed.RequestURI()
}

var loginTemplate = template.Must(template.ParseFS(templates.FS, "login.html"))

func (m *Manager) loginPage(w http.ResponseWriter, r *http.Request) {
	if _, user := m.authenticate(r); user != nil {
		http.Redirect(w, r, "/lobby", http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	link := m.loginPath
	query := url.Values{}
	if invite := r.URL.Query().Get("invite"); invite != "" && len(invite) <= 128 {
		query.Set("invite", invite)
	}
	if next := safeReturn(r.URL.Query().Get("next")); next != "" {
		query.Set("next", next)
	}
	if len(query) > 0 {
		link += "?" + query.Encode()
	}
	loginTemplate.Execute(w, loginData{LoginURL: link, ProviderName: m.provider.Name()})
}

func (m *Manager) login(w http.ResponseWriter, r *http.Request) {
	if !m.loginLimiter.Allow() {
		w.Header().Set("Retry-After", "1")
		http.Error(w, "Too many sign-in attempts. Try again shortly.", http.StatusTooManyRequests)
		return
	}
	state := rand.Text()
	now := time.Now()
	attempt := loginAttempt{Expires: now.Add(stateLifetime), ReturnTo: safeReturn(r.URL.Query().Get("next"))}
	if invite := r.URL.Query().Get("invite"); len(invite) <= 128 {
		attempt.Invite = invite
	}
	var options []oauth2.AuthCodeOption
	if _, ok := m.provider.(tokenProvider); ok {
		attempt.Nonce, attempt.Verifier = rand.Text(), oauth2.GenerateVerifier()
		options = []oauth2.AuthCodeOption{oidc.Nonce(attempt.Nonce), oauth2.S256ChallengeOption(attempt.Verifier)}
	}
	m.mu.Lock()
	for key, attempt := range m.states {
		if !now.Before(attempt.Expires) {
			delete(m.states, key)
		}
	}
	if len(m.states) >= 1000 {
		m.mu.Unlock()
		http.Error(w, "Too many sign-in attempts. Try again shortly.", http.StatusTooManyRequests)
		return
	}
	m.states[state] = attempt
	m.mu.Unlock()
	m.setCookie(w, stateCookie, state, int(stateLifetime.Seconds()))
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, m.oauth.AuthCodeURL(state, options...), http.StatusFound)
}

func (m *Manager) callback(w http.ResponseWriter, r *http.Request) {
	if !m.loginLimiter.Allow() {
		w.Header().Set("Retry-After", "1")
		http.Error(w, "Too many sign-in attempts. Try again shortly.", http.StatusTooManyRequests)
		return
	}
	cookie, err := r.Cookie(stateCookie)
	state := r.URL.Query().Get("state")
	var attempt loginAttempt
	if err == nil && state != "" && subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) == 1 {
		m.mu.Lock()
		attempt = m.states[state]
		delete(m.states, state)
		m.mu.Unlock()
	}
	m.setCookie(w, stateCookie, "", -1)
	if !time.Now().Before(attempt.Expires) {
		http.Error(w, "Sign-in expired or invalid. Start again from /login.", http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("error") != "" || r.URL.Query().Get("code") == "" {
		m.loginError(w, "Sign-in was cancelled. You can try again.", http.StatusBadRequest)
		return
	}
	ctx := context.WithValue(r.Context(), oauth2.HTTPClient, m.client)
	var options []oauth2.AuthCodeOption
	if attempt.Verifier != "" {
		options = append(options, oauth2.VerifierOption(attempt.Verifier))
	}
	token, err := m.oauth.Exchange(ctx, r.URL.Query().Get("code"), options...)
	if err != nil || token.AccessToken == "" || !strings.EqualFold(token.TokenType, "Bearer") {
		m.loginError(w, "Sign-in failed. Please try again.", http.StatusBadGateway)
		return
	}
	// OIDC verifies the ID token and nonce; profile-only providers use
	// the access token with the exchange client's HTTP policy.
	user, err := providerUser(ctx, m.provider, token, attempt.Nonce)
	if err != nil || user.ID == "" || user.Name == "" {
		m.loginError(w, "Sign-in failed. Please try again.", http.StatusBadGateway)
		return
	}
	var logoutHint string
	if p, ok := m.provider.(*oidcProvider); ok && p.logoutEndpoint != nil {
		// UserFromToken verified this ID token. Never retain access or refresh tokens.
		logoutHint, _ = token.Extra("id_token").(string)
	}
	started, err := m.admitAndStartSession(w, r, user, attempt.Invite, logoutHint)
	if err != nil {
		switch {
		case errors.Is(err, persistence.ErrInvitation):
			m.loginError(w, "An administrator invitation is required to join this server. Ask your host for a new invitation link.", http.StatusForbidden)
		case errors.Is(err, persistence.ErrWhitelistFull):
			m.loginError(w, "The whitelist is full. Ask your host to free a place, then reopen the same invitation link before it expires.", http.StatusConflict)
		case errors.Is(err, persistence.ErrStorageLimit):
			m.loginError(w, "Sign-in could not be saved because server storage is full. Ask your host to free space, then reopen the same invitation link.", http.StatusInsufficientStorage)
		default:
			m.loginError(w, "Sign-in could not be saved. Ask your host to check server storage, then reopen the same invitation link.", http.StatusInternalServerError)
		}
		return
	}
	if !started {
		m.loginError(w, "Too many login sessions. Sign out of an unused browser before trying again.", http.StatusTooManyRequests)
		return
	}
	if attempt.ReturnTo == "" {
		attempt.ReturnTo = "/lobby"
	}
	http.Redirect(w, r, attempt.ReturnTo, http.StatusSeeOther)
}

func (m *Manager) loginError(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	loginTemplate.Execute(w, loginData{Error: message, LoginURL: m.loginPath, ProviderName: m.provider.Name()})
}
