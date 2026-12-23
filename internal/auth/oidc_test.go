package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"golang.org/x/oauth2"

	"tableTop/main/internal/app/persistence"
)

const realmPath = "/realms/tabletop"
const discoveryPath = realmPath + "/.well-known/openid-configuration"

type oidcFixture struct {
	mux                   *http.ServeMux
	config                Config
	signer                jose.Signer
	discovery, claims     map[string]any
	profile, token        map[string]any
	post                  bool
	keys, exchanges, info atomic.Int32
}

func newOIDCFixture(t *testing.T) *oidcFixture {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "one"))
	if err != nil {
		t.Fatal(err)
	}
	f := &oidcFixture{mux: http.NewServeMux(), signer: signer}
	server := httptest.NewTLSServer(f.mux)
	t.Cleanup(server.Close)
	issuer := server.URL + realmPath
	f.config = Config{ClientID: "client", ClientSecret: "fixture-secret", RedirectURL: "https://board.example/auth/oidc/callback", HTTPClient: server.Client(), OIDC: &OIDCConfig{IssuerURL: issuer}}
	f.discovery = map[string]any{
		"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token",
		"jwks_uri": issuer + "/keys", "userinfo_endpoint": issuer + "/userinfo", "id_token_signing_alg_values_supported": []string{"ES256"},
	}
	f.claims = map[string]any{
		"iss": issuer, "aud": "client", "sub": "player", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
		"name": "Player", "roles": []string{"admin"}, "IsGM": true, "IsAdmin": true, "email": "admin@example.com",
	}
	f.token = map[string]any{"access_token": "fixture-access", "token_type": "Bearer"}
	f.profile = map[string]any{"sub": "player", "name": "UserInfo Player"}
	f.mux.HandleFunc(discoveryPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(f.discovery)
	})
	f.mux.HandleFunc(realmPath+"/keys", func(w http.ResponseWriter, r *http.Request) {
		f.keys.Add(1)
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "one", Use: "sig", Algorithm: "ES256"}}})
	})
	f.mux.HandleFunc(realmPath+"/userinfo", func(w http.ResponseWriter, r *http.Request) {
		f.info.Add(1)
		if r.Header.Get("Authorization") != "Bearer fixture-access" {
			t.Error("missing UserInfo bearer token")
		}
		json.NewEncoder(w).Encode(f.profile)
	})
	f.mux.HandleFunc("/redirected", func(w http.ResponseWriter, r *http.Request) {
		t.Error("provider HTTP redirect followed")
	})
	return f
}

func (f *oidcFixture) manager(t *testing.T) *Manager {
	t.Helper()
	m, err := New(f.config)
	if err != nil {
		t.Fatal(err)
	}
	if m.client.Timeout != 10*time.Second || m.client.CheckRedirect == nil || f.keys.Load() != 0 {
		t.Fatal("expected a bounded client and deferred JWKS lookup")
	}
	return m
}

func (f *oidcFixture) sign(t *testing.T) string {
	t.Helper()
	data, err := json.Marshal(f.claims)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := f.signer.Sign(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := signed.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (f *oidcFixture) start(t *testing.T, m *Manager, next, invite string) *http.Request {
	t.Helper()
	params := url.Values{"next": {next}, "invite": {invite}}
	start := serveAuth(m, httptest.NewRequest("GET", "/auth/oidc/login?"+params.Encode(), nil))
	target, err := url.Parse(start.Header().Get("Location"))
	if err != nil || start.Code != 302 || target.Scheme+"://"+target.Host+target.Path != f.discovery["authorization_endpoint"] {
		t.Fatal("incorrect OIDC authorization endpoint")
	}
	query := target.Query()
	state, nonce, challenge := query.Get("state"), query.Get("nonce"), query.Get("code_challenge")
	if nonce == "" || state == "" || nonce == state || challenge == "" || query.Get("code_challenge_method") != "S256" || query.Get("scope") != "openid profile" || query.Get("response_type") != "code" || query.Get("client_id") != f.config.ClientID || query.Get("redirect_uri") != f.config.RedirectURL {
		t.Fatal("incorrect OIDC authorization parameters")
	}
	if start.Header().Get("Referrer-Policy") != "no-referrer" || query.Has("invite") || query.Has("next") || query.Has("code_verifier") || query.Has("client_secret") || invite != "" && strings.Contains(target.String(), invite) {
		t.Fatal("private state exposed in authorization request")
	}
	cookies := start.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != stateCookie || cookies[0].Value != state || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].MaxAge != 600 || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatal("incorrect OIDC state cookie")
	}
	if _, override := f.claims["nonce"]; !override {
		f.claims["nonce"] = nonce
	} else if f.claims["nonce"] == nil {
		delete(f.claims, "nonce")
	}
	if _, override := f.token["id_token"]; !override {
		f.token["id_token"] = f.sign(t)
	} else if f.token["id_token"] == nil {
		delete(f.token, "id_token")
	}
	f.mux.HandleFunc(realmPath+"/token", func(w http.ResponseWriter, r *http.Request) {
		f.exchanges.Add(1)
		if err := r.ParseForm(); err != nil || r.Method != "POST" || r.PostForm.Get("code") != "fixture-code" || r.PostForm.Get("redirect_uri") != f.config.RedirectURL || r.PostForm.Get("grant_type") != "authorization_code" {
			t.Error("incorrect token exchange")
		}
		id, secret, basic := r.BasicAuth()
		if f.post {
			id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
		} else if r.PostForm.Has("client_secret") {
			t.Error("unexpected client secret in form")
		}
		if basic == f.post || id != f.config.ClientID || secret != f.config.ClientSecret {
			t.Error("incorrect client authentication method or credentials")
		}
		verifier := r.PostForm.Get("code_verifier")
		hash := sha256.Sum256([]byte(verifier))
		if len(verifier) < 43 || base64.RawURLEncoding.EncodeToString(hash[:]) != challenge || strings.Contains(target.String(), verifier) {
			t.Error("invalid S256 PKCE binding")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(f.token)
	})
	callback := httptest.NewRequest("GET", "/auth/oidc/callback?code=fixture-code&state="+state, nil)
	callback.AddCookie(cookies[0])
	return callback
}

func serveAuth(m *Manager, request *http.Request) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	m.RegisterRoutes(mux)
	response := httptest.NewRecorder()
	m.Middleware(mux).ServeHTTP(response, request)
	return response
}

func checkCallback(t *testing.T, m *Manager, request *http.Request, status int) *http.Cookie {
	t.Helper()
	before := len(m.sessions)
	result := serveAuth(m, request)
	if result.Code != status || result.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatalf("callback got %d, want %d with same-origin policy", result.Code, status)
	}
	for _, sensitive := range []string{"fixture-secret", "fixture-code", "fixture-access", "remote-detail", "fixture-id-token"} {
		if strings.Contains(result.Body.String(), sensitive) || strings.Contains(result.Header().Get("Location"), sensitive) {
			t.Fatal("callback leaked private information")
		}
	}
	var cookie *http.Cookie
	for _, c := range result.Result().Cookies() {
		if c.Name == sessionCookie {
			cookie = c
		}
	}
	if status == 303 {
		if cookie == nil || !cookie.Secure || !cookie.HttpOnly || cookie.MaxAge != 43200 || cookie.SameSite != http.SameSiteLaxMode {
			t.Fatal("missing or insecure session")
		}
		t.Cleanup(func() { m.removeSession(cookie.Value) })
	} else if cookie != nil || len(m.sessions) != before || !strings.Contains(result.Body.String(), "Sign-in") && !strings.Contains(result.Body.String(), "invitation") {
		t.Fatal("failed sign-in created a session or lacked a safe retry message")
	}
	return cookie
}

func TestOIDCUserID(t *testing.T) {
	if OIDCUserID("https://login.example/realms/test", "Alice-42") != "oidc:41ffc6e98819606f6fad80ed5fe46d15ec17f1047e1931888336ffeca9bf5a33" {
		t.Fatal("unexpected issuer/subject ID encoding")
	}
}

func TestOIDCLoginPKCEAdmissionReplayAndLogout(t *testing.T) {
	for _, test := range []struct {
		name    string
		methods []string
		post    bool
	}{
		{"default basic", nil, false},
		{"prefer basic", []string{"client_secret_post", "client_secret_basic"}, false},
		{"post only", []string{"client_secret_post"}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newOIDCFixture(t)
			f.post = test.post
			if test.methods != nil {
				f.discovery["token_endpoint_auth_methods_supported"] = test.methods
			}
			admin := OIDCUserID(f.config.OIDC.IssuerURL, "player")
			access, err := persistence.NewAccessLibrary(t.TempDir(), []string{admin}, nil)
			if err != nil {
				t.Fatal(err)
			}
			f.config.Access = access
			f.config.OIDC.DisplayName = "  Realm <test> & Co  "
			f.claims["aud"] = []string{"other", "client"}
			f.claims["azp"] = "client"
			f.claims["preferred_username"] = "ignored"
			f.claims["iat"] = time.Now().Add(4 * time.Minute).Unix()
			hash := sha256.Sum256([]byte("fixture-access"))
			f.claims["at_hash"] = base64.RawURLEncoding.EncodeToString(hash[:16])
			m := f.manager(t)
			page := serveAuth(m, httptest.NewRequest("GET", "/login", nil))
			if !strings.Contains(page.Body.String(), "Sign in with Realm &lt;test&gt; &amp; Co") || !strings.Contains(page.Body.String(), `href="/auth/oidc/login"`) {
				t.Fatal("missing escaped OIDC sign-in button")
			}
			callback := f.start(t, m, "", "")
			cookie := checkCallback(t, m, callback, 303)
			request := httptest.NewRequest("GET", "/admin/invites", nil)
			request.AddCookie(cookie)
			_, user := m.authenticate(request)
			if user == nil || *user != (User{ID: admin, Name: "Player", IsAdmin: true}) || serveAuth(m, request).Code != 200 || f.keys.Load() != 1 || f.info.Load() != 0 {
				t.Fatal("unexpected verified administrator identity or remote lookup")
			}
			checkCallback(t, m, callback, 400)
			if f.exchanges.Load() != 1 {
				t.Fatal("OIDC code exchanged more than once")
			}
			logout := httptest.NewRequest("POST", "/auth/logout", nil)
			logout.AddCookie(cookie)
			if serveAuth(m, logout).Code != 303 || serveAuth(m, request).Code != 303 {
				t.Fatal("logout did not revoke session")
			}
		})
	}
}

func TestOIDCBrowserLogout(t *testing.T) {
	for _, tc := range []struct {
		name, endpoint string
		providerLogout bool
	}{
		{"discovered", "/logout", true},
		{"absent", "", false},
		{"cross-origin", "https://other.example/logout", false},
		{"preset query", "/logout?post_logout_redirect_uri=https://other.example", false},
		{"fragment", "/logout#fragment", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newOIDCFixture(t)
			endpoint := tc.endpoint
			if strings.HasPrefix(endpoint, "/") {
				endpoint = f.config.OIDC.IssuerURL + endpoint
			}
			if endpoint != "" {
				f.discovery["end_session_endpoint"] = endpoint
			}
			f.token["refresh_token"] = "fixture-refresh"
			m := f.manager(t)
			cookie := checkCallback(t, m, f.start(t, m, "", ""), 303)
			idToken := f.token["id_token"].(string)
			logout := httptest.NewRequest("POST", "/auth/logout?next=https://other.example", nil)
			logout.AddCookie(cookie)
			checkLocal := func(result *httptest.ResponseRecorder) {
				t.Helper()
				if result.Code != 303 || result.Header().Get("Location") != "/login" || strings.Contains(result.Body.String(), idToken) {
					t.Fatal("expected local logout without token disclosure")
				}
			}
			result := serveAuth(m, logout)
			if tc.providerLogout {
				h := result.Header()
				if result.Code != 200 || h.Get("Location") != "" || !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
					t.Fatal("expected an HTML logout form, not a redirect")
				}
				if !strings.Contains(h.Get("Cache-Control"), "no-store") || h.Get("Referrer-Policy") != "no-referrer" {
					t.Fatal("logout page may be cached or disclose referrer")
				}
				body := result.Body.String()
				for _, secret := range []string{f.config.ClientSecret, "fixture-access", "fixture-refresh", "fixture-code", cookie.Value} {
					if strings.Contains(body, secret) {
						t.Fatal("logout page exposed private credentials")
					}
				}
				form := regexp.MustCompile(`(?s)(<form\b[^>]*>)(.*?)</form>`).FindStringSubmatch(body)
				if form == nil || !strings.Contains(strings.ToLower(form[1]), `method="post"`) || !strings.Contains(form[1], `action="`+endpoint+`"`) {
					t.Fatal("expected POST to the unmodified discovered logout endpoint")
				}
				want := map[string]string{"id_token_hint": idToken, "client_id": f.config.ClientID, "post_logout_redirect_uri": "https://board.example/login"}
				inputs := regexp.MustCompile(`<input\b[^>]*>`).FindAllString(form[2], -1)
				if len(inputs) != len(want) || strings.Count(body, idToken) != 1 {
					t.Fatal("unexpected logout parameters or ID token outside the form")
				}
				got := make(map[string]string)
				attr := regexp.MustCompile(`\s(\w+)="([^"]*)"`)
				for _, input := range inputs {
					attrs := make(map[string]string)
					for _, match := range attr.FindAllStringSubmatch(input, -1) {
						attrs[match[1]] = html.UnescapeString(match[2])
					}
					if attrs["type"] != "hidden" {
						t.Fatal("expected hidden logout fields")
					}
					got[attrs["name"]] = attrs["value"]
				}
				if !maps.Equal(got, want) {
					t.Fatal("incorrect logout parameters")
				}
				script := regexp.MustCompile(`(?s)<script\b[^>]*nonce="([^"]+)"[^>]*>(.*?)</script>`).FindStringSubmatch(body)
				if script == nil || !strings.Contains(script[2], ".submit()") || !strings.Contains(h.Get("Content-Security-Policy"), "script-src 'nonce-"+html.UnescapeString(script[1])+"'") {
					t.Fatal("expected auto-submit script with matching CSP nonce")
				}
			} else {
				checkLocal(result)
			}
			cookies := result.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Name != sessionCookie || cookies[0].MaxAge >= 0 {
				t.Fatal("session cookie not cleared")
			}
			if _, user := m.authenticate(logout); user != nil {
				t.Fatal("replayed cookie still usable")
			}
			checkLocal(serveAuth(m, logout))
		})
	}
}

func TestOIDCClaimsFailClosed(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*oidcFixture)
	}{
		{"missing ID token", func(f *oidcFixture) { f.token["id_token"] = nil }},
		{"invalid ID token", func(f *oidcFixture) { f.token["id_token"] = "fixture-id-token" }},
		{"bad signature", func(f *oidcFixture) { f.signer = newOIDCFixture(t).signer }},
		{"wrong issuer", func(f *oidcFixture) { f.claims["iss"] = f.config.OIDC.IssuerURL + "/" }},
		{"missing audience", func(f *oidcFixture) { delete(f.claims, "aud") }},
		{"wrong audience", func(f *oidcFixture) { f.claims["aud"] = "other" }},
		{"expired", func(f *oidcFixture) { f.claims["exp"] = time.Now().Add(-time.Minute).Unix() }},
		{"missing expiry", func(f *oidcFixture) { delete(f.claims, "exp") }},
		{"missing issued time", func(f *oidcFixture) { delete(f.claims, "iat") }},
		{"future issued time", func(f *oidcFixture) { f.claims["iat"] = time.Now().Add(6 * time.Minute).Unix() }},
		{"missing subject", func(f *oidcFixture) { delete(f.claims, "sub") }},
		{"empty subject", func(f *oidcFixture) { f.claims["sub"] = "" }},
		{"oversize subject", func(f *oidcFixture) { f.claims["sub"] = strings.Repeat("é", 128) }},
		{"missing nonce", func(f *oidcFixture) { f.claims["nonce"] = nil }},
		{"wrong nonce", func(f *oidcFixture) { f.claims["nonce"] = "other" }},
		{"wrong authorized party", func(f *oidcFixture) { f.claims["azp"] = "other" }},
		{"empty authorized party", func(f *oidcFixture) { f.claims["azp"] = "" }},
		{"multiple audiences no party", func(f *oidcFixture) { f.claims["aud"] = []string{"client", "other"} }},
		{"multiple audiences wrong party", func(f *oidcFixture) { f.claims["aud"] = []string{"client", "other"}; f.claims["azp"] = "other" }},
		{"invalid access hash", func(f *oidcFixture) { f.claims["at_hash"] = "wrong" }},
		{"empty access hash", func(f *oidcFixture) { f.claims["at_hash"] = "" }},
		{"null access hash", func(f *oidcFixture) { f.claims["at_hash"] = nil }},
		{"non-bearer token", func(f *oidcFixture) { f.token["token_type"] = "MAC" }},
		{"no access token", func(f *oidcFixture) { delete(f.token, "access_token") }},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newOIDCFixture(t)
			test.change(f)
			m := f.manager(t)
			callback := f.start(t, m, "", "")
			checkCallback(t, m, callback, 502)
			checkCallback(t, m, callback, 400)
			if f.exchanges.Load() != 1 || f.info.Load() != 0 {
				t.Fatal("unexpected token retry or UserInfo request")
			}
		})
	}
}

func TestOIDCProfileFallback(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*oidcFixture)
		want   string
		calls  int32
	}{
		{"ID username", func(f *oidcFixture) { f.claims["preferred_username"] = " Alice " }, "Alice", 0},
		{"UserInfo name", func(f *oidcFixture) { f.profile["preferred_username"] = "ignored" }, "UserInfo Player", 1},
		{"UserInfo username", func(f *oidcFixture) { f.profile = map[string]any{"sub": "player", "preferred_username": "Bob"} }, "Bob", 1},
		{"bare profile", func(f *oidcFixture) { delete(f.profile, "name") }, "player", 1},
		{"not advertised", func(f *oidcFixture) { delete(f.discovery, "userinfo_endpoint") }, "player", 0},
		{"subject mismatch", func(f *oidcFixture) { f.profile["sub"] = "other" }, "", 1},
		{"no subject", func(f *oidcFixture) { delete(f.profile, "sub") }, "", 1},
		{"invalid profile", func(f *oidcFixture) { f.profile["name"] = []int{1} }, "", 1},
		{"error response", func(f *oidcFixture) { f.profile["error"] = "remote-detail" }, "", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newOIDCFixture(t)
			f.claims["name"] = " "
			test.change(f)
			m := f.manager(t)
			callback := f.start(t, m, "", "")
			if test.want == "" {
				checkCallback(t, m, callback, 502)
			} else {
				cookie := checkCallback(t, m, callback, 303)
				if user := m.sessions[cookie.Value].user; user.Name != test.want || user.IsGM || user.IsAdmin || user.AvatarURL != "" {
					t.Fatal("incorrect profile or elevated access")
				}
			}
			if f.info.Load() != test.calls {
				t.Fatal("unexpected UserInfo calls")
			}
		})
	}
}

func TestOIDCInvitationAdmission(t *testing.T) {
	for _, invited := range []bool{false, true} {
		f := newOIDCFixture(t)
		admin := OIDCUserID(f.config.OIDC.IssuerURL, "admin")
		player := OIDCUserID(f.config.OIDC.IssuerURL, "player")
		access, err := persistence.NewAccessLibrary(t.TempDir(), []string{admin}, nil)
		if err != nil {
			t.Fatal(err)
		}
		f.config.Access = access
		m := f.manager(t)
		invite := ""
		if invited {
			invite, err = access.CreateInvitation(admin)
			if err != nil {
				t.Fatal(err)
			}
		}
		callback := f.start(t, m, "", invite)
		if !invited {
			checkCallback(t, m, callback, 403)
			if access.Allowed(player) {
				t.Fatal("provider profile granted admission")
			}
			continue
		}
		cookie := checkCallback(t, m, callback, 303)
		if !access.Allowed(player) || len(access.Invitations(admin)) != 0 || m.sessions[cookie.Value].user != (User{ID: player, Name: "Player"}) {
			t.Fatal("incorrect invitation admission or elevated privilege")
		}
		adminLogin := httptest.NewRecorder()
		m.newSession(adminLogin, User{ID: admin, IsAdmin: true}, "")
		adminCookie := adminLogin.Result().Cookies()[0]
		t.Cleanup(func() { m.removeSession(adminCookie.Value) })
		list := httptest.NewRequest("GET", "/admin/whitelist", nil)
		list.AddCookie(adminCookie)
		page := serveAuth(m, list)
		if page.Code != 200 || !strings.Contains(page.Body.String(), player) || !strings.Contains(page.Body.String(), "Player") {
			t.Fatal("whitelist missing OIDC identity")
		}
		form := url.Values{"member": {player}, "confirm": {"remove"}}
		remove := httptest.NewRequest("POST", "/admin/whitelist/remove", strings.NewReader(form.Encode()))
		remove.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		remove.AddCookie(adminCookie)
		if serveAuth(m, remove).Code != 303 || access.Allowed(player) || m.sessions[cookie.Value] != nil {
			t.Fatal("OIDC removal did not end access")
		}
		if access.Admit(player, "") == nil {
			t.Fatal("removed OIDC account could rejoin without a new invitation")
		}
	}
}

func TestOIDCInvalidAttempts(t *testing.T) {
	for _, scenario := range []string{"cancelled", "missing cookie", "wrong cookie", "expired", "missing code"} {
		t.Run(scenario, func(t *testing.T) {
			f := newOIDCFixture(t)
			m := f.manager(t)
			callback := f.start(t, m, "", "")
			state := callback.URL.Query().Get("state")
			switch scenario {
			case "cancelled":
				callback.URL.RawQuery += "&error=remote-detail"
			case "missing cookie":
				callback.Header.Del("Cookie")
			case "wrong cookie":
				callback.Header.Set("Cookie", stateCookie+"=wrong")
			case "expired":
				attempt := m.states[state]
				attempt.Expires = time.Now().Add(-time.Minute)
				m.states[state] = attempt
			case "missing code":
				callback.URL.RawQuery = "state=" + state
			}
			checkCallback(t, m, callback, 400)
			if f.exchanges.Load() != 0 {
				t.Fatal("invalid state or cancellation reached token exchange")
			}
		})
	}
}

func TestOIDCDiscoveryPolicy(t *testing.T) {
	for _, raw := range []string{"", "https://user:remote-detail@issuer.invalid", "https://issuer.invalid?", "https://issuer.invalid?q=a", "https://issuer.invalid#", "http://broker:8080", "https://:443", "file:///realm"} {
		if _, err := NewOIDCProvider(context.Background(), OIDCConfig{IssuerURL: raw}, "client"); err == nil || strings.Contains(err.Error(), "remote-detail") {
			t.Fatal("invalid issuer accepted or exposed")
		}
	}
	if parseOIDCURL("http://broker:8080/realms/demo", true) == nil || parseOIDCURL("http://broker:8080/realms/demo", false) != nil || parseOIDCURL("http://[::1]/realm", false) == nil || parseOIDCURL("http://127.0.0.1/realm", false) == nil {
		t.Fatal("incorrect isolated HTTP policy")
	}
	for _, field := range []string{"authorization_endpoint", "token_endpoint", "jwks_uri", "userinfo_endpoint"} {
		t.Run(field, func(t *testing.T) {
			for _, raw := range []string{"", "/relative", "https://host/#fragment", "https://remote-detail@host/path", "http://127.0.0.1/downgrade", "http://broker/downgrade", "https://host:65536"} {
				f := newOIDCFixture(t)
				f.config.OIDC.AllowHTTP = true
				f.discovery[field] = raw
				if _, err := New(f.config); err == nil || strings.Contains(err.Error(), "remote-detail") {
					t.Fatal("accepted or exposed unsafe endpoint")
				}
			}
		})
	}
	for _, methods := range []any{[]string{"private_key_jwt", "none"}, []string{}, []any{nil}, "remote-detail", nil} {
		f := newOIDCFixture(t)
		f.discovery["token_endpoint_auth_methods_supported"] = methods
		if _, err := New(f.config); err == nil || strings.Contains(err.Error(), "remote-detail") {
			t.Fatal("invalid token authentication methods accepted or exposed")
		}
	}
	f := newOIDCFixture(t)
	f.discovery["issuer"] = f.config.OIDC.IssuerURL + "/remote-detail"
	if _, err := New(f.config); err == nil || strings.Contains(err.Error(), "remote-detail") {
		t.Fatal("incorrect discovery issuer accepted or exposed")
	}
	f = newOIDCFixture(t)
	f.config.HTTPClient = nil
	if _, err := New(f.config); err == nil {
		t.Fatal("untrusted TLS certificate accepted")
	}
	f = newOIDCFixture(t)
	f.config.Provider = NewDiscordProvider()
	if _, err := New(f.config); err == nil {
		t.Fatal("ambiguous provider accepted")
	}
}

func TestOIDCLoopbackDiscovery(t *testing.T) {
	f := newOIDCFixture(t)
	server := httptest.NewServer(f.mux)
	defer server.Close()
	issuer := server.URL + realmPath
	f.config.OIDC.IssuerURL = issuer
	f.config.HTTPClient = nil
	f.discovery["issuer"] = issuer
	f.discovery["authorization_endpoint"] = issuer + "/authorize"
	f.discovery["token_endpoint"] = issuer + "/token"
	f.discovery["jwks_uri"] = issuer + "/keys"
	delete(f.discovery, "userinfo_endpoint")
	f.claims["iss"] = issuer
	f.claims["sub"] = strings.Repeat("A", 255)
	m := f.manager(t)
	checkCallback(t, m, f.start(t, m, "", ""), 303)
}

func TestOIDCRemoteErrorsAndRedirects(t *testing.T) {
	for _, path := range []string{discoveryPath, realmPath + "/token", realmPath + "/keys", realmPath + "/userinfo"} {
		for _, status := range []int{307, 401} {
			t.Run(path+"/"+http.StatusText(status), func(t *testing.T) {
				f := newOIDCFixture(t)
				delete(f.claims, "name")
				method := "GET"
				if path == realmPath+"/token" {
					method = "POST"
				}
				var calls atomic.Int32
				f.mux.HandleFunc(method+" "+path, func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					w.Header().Set("Location", "/redirected")
					http.Error(w, "remote-detail fixture-secret fixture-access", status)
				})
				if path == discoveryPath {
					if _, err := New(f.config); err == nil || strings.ContainsAny(err.Error(), "\r\n") || strings.Contains(err.Error(), "remote-detail") || strings.Contains(err.Error(), "fixture-") {
						t.Fatal("discovery failure ignored or leaked")
					}
				} else {
					m := f.manager(t)
					checkCallback(t, m, f.start(t, m, "", ""), 502)
				}
				if calls.Load() != 1 {
					t.Fatal("unexpected request count")
				}
			})
		}
	}
}

func TestOIDCDiscoveryContextCancelledBeforeKeyFetch(t *testing.T) {
	f := newOIDCFixture(t)
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), oauth2.HTTPClient, f.config.HTTPClient))
	p, err := NewOIDCProvider(ctx, *f.config.OIDC, f.config.ClientID)
	cancel()
	if err != nil || f.keys.Load() != 0 {
		t.Fatal("expected discovery without eager key fetch")
	}
	f.config.Provider, f.config.OIDC = p, nil
	m := f.manager(t)
	checkCallback(t, m, f.start(t, m, "", ""), 303)
	if f.keys.Load() != 1 {
		t.Fatal("expected key fetch after discovery ended")
	}
}
