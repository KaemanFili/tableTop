package main

import (
	"flag"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSocketOriginStartupValidationPrecedesDependencies(t *testing.T) {
	for _, raw := range []string{"", " ", "http://localhost", "https://board.example,", "https://%"} {
		t.Run(raw, func(t *testing.T) {
			t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", raw)
			t.Setenv("TABLETOP_STORAGE_LIMIT_BYTES", "not-a-number")
			t.Setenv("TABLETOP_AUTH_PROVIDER", "oidc")
			t.Setenv("OIDC_ALLOW_HTTP", "true")
			t.Setenv("OIDC_ISSUER_URL", "not-a-url")
			previousFlags, previousArgs := flag.CommandLine, os.Args
			flag.CommandLine = flag.NewFlagSet("origin-startup-test", flag.ContinueOnError)
			os.Args = []string{"tabletop"}
			t.Cleanup(func() {
				flag.CommandLine, os.Args = previousFlags, previousArgs
			})
			err := run()
			if err == nil || !strings.Contains(err.Error(), "configure WebSocket origins") || !strings.Contains(err.Error(), "TABLETOP_WEBSOCKET_ALLOWED_ORIGINS") {
				t.Fatalf("startup did not reject origins before other dependencies: %v", err)
			}
		})
	}
}

func TestSocketOriginConfiguration(t *testing.T) {
	clearAuthenticationEnvironment(t)
	t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", "https://board.example,https://alias.example:8443")
	policy, err := configureSocketOriginPolicy(false)
	if err != nil || policy == nil {
		t.Fatalf("configured policy=%v error=%v", policy != nil, err)
	}
	request := httptest.NewRequest("GET", "http://internal.example/ws", nil)
	request.Header.Set("Origin", "https://board.example")
	if !policy(request) {
		t.Fatal("configured HTTPS origin rejected over internal HTTP")
	}
	request.Header.Set("Origin", "http://board.example")
	if policy(request) {
		t.Fatal("normal mode accepted HTTP origin")
	}
	t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", "invalid,http://%")
	dev, err := configureSocketOriginPolicy(true)
	if err != nil || dev == nil {
		t.Fatalf("explicit dev did not ignore invalid production config: %v", err)
	}
	request.Host = "localhost:18080"
	request.Header.Set("Origin", "http://localhost:18080")
	if !dev(request) {
		t.Fatal("explicit dev rejected same-host HTTP")
	}
	request.Header.Set("Origin", "http://other.example:18080")
	if dev(request) {
		t.Fatal("explicit dev accepted foreign host")
	}
	request.Header.Del("Origin")
	if !dev(request) || !policy(request) {
		t.Fatal("missing Origin is not supported")
	}
}

func clearAuthenticationEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{"TABLETOP_GM_PASSWORD", "TABLETOP_GM_PASSWORD_FILE", "TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", "TABLETOP_AUTH_PROVIDER", "TABLETOP_ADMIN_USER_IDS", "AUTH_CLIENT_ID", "AUTH_CLIENT_SECRET", "AUTH_CLIENT_SECRET_FILE", "AUTH_REDIRECT_URL", "OIDC_ISSUER_URL", "OIDC_DISPLAY_NAME", "OIDC_ALLOW_HTTP", "OAUTH2_CLIENT_ID", "OAUTH2_CLIENT_SECRET", "OAUTH2_CLIENT_SECRET_FILE", "OAUTH2_REDIRECT_URL"} {
		t.Setenv(name, "") // Restore the original environment at cleanup.
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStartupMode(t *testing.T) {
	clearAuthenticationEnvironment(t)
	t.Setenv("TABLETOP_MONGODB_URI", "mongodb://mongo:27017")
	private, addr := startupMode(false)
	if !private || addr != "127.0.0.1:18080" {
		t.Fatalf("unconfigured startup: private=%t addr=%s", private, addr)
	}
	if manager, err := configureAuthentication(private, t.TempDir(), nil); err != nil || manager != nil {
		t.Fatal("default board required authentication")
	}
	if _, err := configureSocketOriginPolicy(private); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"TABLETOP_GM_PASSWORD", "TABLETOP_GM_PASSWORD_FILE", "TABLETOP_AUTH_PROVIDER", "TABLETOP_ADMIN_USER_IDS", "AUTH_CLIENT_SECRET_FILE", "OIDC_ISSUER_URL", "OAUTH2_CLIENT_ID", "TABLETOP_WEBSOCKET_ALLOWED_ORIGINS"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "")
			if private, _ := startupMode(false); private {
				t.Fatal("empty auth setting bypassed validation")
			}
			t.Setenv(key, "invalid")
			if private, _ := startupMode(false); private {
				t.Fatal("partial auth configuration enabled private board")
			}
			if private, addr := startupMode(true); !private || addr != ":18080" {
				t.Fatal("explicit -dev no longer supports Compose")
			}
		})
	}
}

func TestInviteStartup(t *testing.T) {
	clearAuthenticationEnvironment(t)
	dir := t.TempDir()
	t.Setenv("TABLETOP_AUTH_PROVIDER", "invite")
	for _, origin := range []string{"", "http://board.example", "https://board.example/path", "https://board.example,https://other.example"} {
		t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", origin)
		if _, err := configureSocketOriginPolicy(false); err == nil {
			t.Fatalf("accepted invalid invite origin %q", origin)
		}
	}
	for _, origin := range []string{"http://127.0.0.1:18080", "http://localhost:19080", "https://board.example"} {
		t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", origin)
		if dev, addr := startupMode(false); dev || addr != "127.0.0.1:18080" {
			t.Fatalf("invite host listener for %s: %v %s", origin, dev, addr)
		}
		policy, err := configureSocketOriginPolicy(false)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "http://backend.invalid/", nil)
		r.Header.Set("Origin", origin)
		if !policy(r) {
			t.Fatal("configured origin denied")
		}
		r.Header.Set("Origin", "http://backend.invalid")
		if policy(r) {
			t.Fatal("invite mode trusted the request host")
		}
	}
	if _, err := configureAuthentication(false, dir, nil); err == nil {
		t.Fatal("missing GM password accepted")
	}
	file := dir + "/gm"
	t.Setenv("TABLETOP_GM_PASSWORD_FILE", file)
	if _, err := configureAuthentication(false, dir, nil); err == nil {
		t.Fatal("missing secret file accepted")
	}
	if err := os.WriteFile(file, []byte("test-only-long-password\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	manager, err := configureAuthentication(false, dir, nil)
	if err != nil || manager == nil {
		t.Fatalf("secret file setup: %v", err)
	}
	mux := http.NewServeMux()
	manager.RegisterRoutes(mux)
	r := httptest.NewRequest("POST", "/login", strings.NewReader("password=test-only-long-password"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://board.example")
	w := httptest.NewRecorder()
	manager.Middleware(mux).ServeHTTP(w, r)
	if w.Code != 303 || len(w.Result().Cookies()) != 1 {
		t.Fatal("GM could not sign in with secret file")
	}
	t.Setenv("TABLETOP_GM_PASSWORD", "another-long-password")
	if _, err := configureAuthentication(false, dir, nil); err == nil {
		t.Fatal("two password sources accepted")
	}
	t.Setenv("TABLETOP_GM_PASSWORD_FILE", "")
	t.Setenv("TABLETOP_ADMIN_USER_IDS", "123")
	if _, err := configureAuthentication(false, dir, nil); err == nil {
		t.Fatal("extra admins accepted in invite mode")
	}
	if m, err := configureAuthentication(true, dir, nil); m != nil || err != nil {
		t.Fatal("explicit dev must bypass invite configuration")
	}
}

func TestInviteBrowserOrigin(t *testing.T) {
	clearAuthenticationEnvironment(t)
	t.Setenv("TABLETOP_AUTH_PROVIDER", "invite")
	t.Setenv("TABLETOP_GM_PASSWORD", "test-only-long-password")
	for _, test := range []struct{ configured, browser string }{
		{"https://board.example:08443", "https://board.example:8443"},
		{"HTTPS://[2001:0DB8:0000:0000:0000:0000:0000:0001]:0443", "https://[2001:db8::1]"},
		{"HTTP://LOCALHOST:080", "http://localhost"},
	} {
		t.Run(test.configured, func(t *testing.T) {
			t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", test.configured)
			policy, err := configureSocketOriginPolicy(false)
			if err != nil {
				t.Fatal(err)
			}
			socket := httptest.NewRequest("GET", "/ws", nil)
			socket.Header.Set("Origin", test.browser)
			if !policy(socket) {
				t.Fatalf("socket denied browser origin %q", test.browser)
			}
			manager, err := configureAuthentication(false, t.TempDir(), nil)
			if err != nil {
				t.Fatal(err)
			}
			mux := http.NewServeMux()
			manager.RegisterRoutes(mux)
			login := httptest.NewRequest("POST", "/login", strings.NewReader("password=test-only-long-password"))
			login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			login.Header.Set("Origin", test.browser)
			w := httptest.NewRecorder()
			manager.Middleware(mux).ServeHTTP(w, login)
			cookies := w.Result().Cookies()
			if w.Code != http.StatusSeeOther || len(cookies) != 1 || cookies[0].Secure != strings.HasPrefix(test.browser, "https://") {
				t.Fatalf("incorrect login response for %q: status %d, %d cookies", test.browser, w.Code, len(cookies))
			}
		})
	}
}

func TestAuthenticatedStartupValidatesPluginsBeforeRequests(t *testing.T) {
	clearAuthenticationEnvironment(t)
	t.Setenv("AUTH_CLIENT_ID", "client")
	t.Setenv("AUTH_CLIENT_SECRET", "fixture-secret")
	t.Setenv("AUTH_REDIRECT_URL", "https://board.example/auth/discord/callback")
	t.Setenv("TABLETOP_ADMIN_USER_IDS", "123")
	t.Setenv("TABLETOP_PLUGIN_DIRS", "extra")
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("extra/forest/1", 0755); err != nil {
		t.Fatal(err)
	}
	const manifest = `{"schemaVersion":2,"id":"forest","version":1,"name":"Forest","maps":"maps.json","units":"units.json","statuses":"statuses.json"}`
	if err := os.WriteFile("extra/forest/1/plugin.json", []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	authentication, err := configureAuthentication(false, "data", nil)
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	defer log.SetOutput(log.Writer())
	log.SetOutput(&output)
	policy := func(*http.Request) bool { return false }
	if err := registerAuthenticatedRoutes(http.NewServeMux(), authentication, nil, nil, policy); err != nil {
		t.Fatal(err)
	}
	// The manifest is valid, but the content files are missing. Only full
	// discovery will reject it, and the bundled fallback must still load.
	if !strings.Contains(output.String(), "Invalid plugin forest/1:") || !strings.Contains(output.String(), "Plugin validation complete: 1 available") {
		t.Fatalf("expected validation before the first request: %s", output.String())
	}
}

func TestAuthenticationStartupSettings(t *testing.T) {
	clearAuthenticationEnvironment(t)
	t.Setenv("TABLETOP_ADMIN_USER_IDS", "123")
	t.Setenv("AUTH_CLIENT_ID", "client")
	t.Setenv("AUTH_CLIENT_SECRET", "fixture-secret")
	t.Setenv("AUTH_REDIRECT_URL", "https://board.example/auth/discord/callback")
	t.Setenv("OAUTH2_CLIENT_SECRET_FILE", "/missing/old-secret")
	for _, provider := range []string{"", "discord"} {
		t.Run("valid-"+provider, func(t *testing.T) {
			t.Setenv("TABLETOP_AUTH_PROVIDER", provider)
			t.Setenv("OIDC_ALLOW_HTTP", "false")
			manager, err := configureAuthentication(false, t.TempDir(), nil)
			if err != nil || manager == nil {
				t.Fatalf("Discord startup failed: %v", err)
			}
			mux := http.NewServeMux()
			manager.RegisterRoutes(mux)
			page := httptest.NewRecorder()
			mux.ServeHTTP(page, httptest.NewRequest("GET", "/login", nil))
			if !strings.Contains(page.Body.String(), "Sign in with Discord") {
				t.Fatal("default or explicit Discord provider changed")
			}
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "remote-detail", 503)
	}))
	defer server.Close()
	for _, test := range []struct {
		name, setting, value string
		provider             string
	}{
		{"missing administrator", "TABLETOP_ADMIN_USER_IDS", "", ""},
		{"delimiters only", "TABLETOP_ADMIN_USER_IDS", " ,\t\n ", "oidc"},
		{"missing client", "AUTH_CLIENT_ID", "", ""},
		{"blank client", "AUTH_CLIENT_ID", "\t", ""},
		{"missing secret", "AUTH_CLIENT_SECRET", "", ""},
		{"blank secret", "AUTH_CLIENT_SECRET", " ", ""},
		{"conflicting sources", "AUTH_CLIENT_SECRET_FILE", "/missing", ""},
		{"missing callback", "AUTH_REDIRECT_URL", "", ""},
		{"insecure callback", "AUTH_REDIRECT_URL", "http://board.example/auth/callback", ""},
		{"wrong path", "AUTH_REDIRECT_URL", "https://board.example/login", ""},
		{"invalid callback port", "AUTH_REDIRECT_URL", "https://board.example:65536/auth/callback", ""},
		{"callback query", "AUTH_REDIRECT_URL", "https://board.example/auth/callback?next=bad", ""},
		{"callback fragment", "AUTH_REDIRECT_URL", "https://board.example/auth/callback#bad", ""},
		{"unknown provider", "TABLETOP_AUTH_PROVIDER", "unsupported", ""},
		{"default with issuer", "OIDC_ISSUER_URL", server.URL, ""},
		{"Discord with label", "OIDC_DISPLAY_NAME", "Other", "discord"},
		{"Discord with HTTP", "OIDC_ALLOW_HTTP", "true", "discord"},
		{"missing issuer", "OIDC_ISSUER_URL", "", "oidc"},
		{"invalid issuer", "OIDC_ISSUER_URL", "http://external.invalid/realm", "oidc"},
		{"failed discovery", "OIDC_ISSUER_URL", server.URL, "oidc"},
		{"invalid HTTP setting", "OIDC_ALLOW_HTTP", "yes", "oidc"},
		{"insecure OIDC callback", "AUTH_REDIRECT_URL", "http://board.example/auth/oidc/callback", "oidc"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("TABLETOP_AUTH_PROVIDER", test.provider)
			if test.provider == "oidc" {
				t.Setenv("OIDC_ISSUER_URL", server.URL)
				t.Setenv("AUTH_REDIRECT_URL", "https://board.example/auth/oidc/callback")
			}
			t.Setenv(test.setting, test.value)
			manager, err := configureAuthentication(false, t.TempDir(), nil)
			if err == nil || manager != nil || strings.Contains(err.Error(), "fixture-secret") || strings.Contains(err.Error(), "remote-detail") {
				t.Fatal("invalid configuration accepted or sensitive error exposed")
			}
			if test.setting != "OIDC_ISSUER_URL" && strings.Contains(err.Error(), "discovery failed") {
				t.Fatal("invalid settings reached discovery")
			}
		})
	}
}

func TestDevelopmentRequiresExplicitFlag(t *testing.T) {
	clearAuthenticationEnvironment(t)
	root := t.TempDir()
	if _, err := configureAuthentication(false, root, nil); err == nil {
		t.Fatal("normal startup allowed missing server access settings")
	}
	t.Setenv("TABLETOP_ADMIN_USER_IDS", "123")
	if _, err := configureAuthentication(false, root, nil); err == nil {
		t.Fatal("administrator IDs allowed missing OAuth settings")
	}
	t.Setenv("OAUTH2_CLIENT_ID", "legacy")
	t.Setenv("OAUTH2_CLIENT_SECRET", "legacy")
	t.Setenv("OAUTH2_REDIRECT_URL", "https://board.example/auth/discord/callback")
	if _, err := configureAuthentication(false, root, nil); err == nil {
		t.Fatal("legacy-only settings enabled authentication")
	}
	// Explicit development ignores OAuth secrets, even an unreadable path.
	t.Setenv("TABLETOP_AUTH_PROVIDER", "invalid")
	t.Setenv("AUTH_CLIENT_SECRET_FILE", "/missing/oauth2-secret")
	if manager, err := configureAuthentication(true, root, nil); err != nil || manager != nil {
		t.Fatalf("explicit development startup: %v", err)
	}
}
