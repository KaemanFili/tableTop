package auth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"tableTop/main/internal/app/persistence"
)

const gmTestSecret = "long-test-password"

func inviteManager(t *testing.T, dir string) *Manager {
	t.Helper()
	for _, key := range []string{"TABLETOP_ADMIN_USER_IDS", "AUTH_CLIENT_ID", "AUTH_CLIENT_SECRET", "AUTH_CLIENT_SECRET_FILE", "AUTH_REDIRECT_URL", "OIDC_ISSUER_URL", "OIDC_DISPLAY_NAME", "OIDC_ALLOW_HTTP", "TABLETOP_GM_PASSWORD_FILE"} {
		t.Setenv(key, "")
	}
	t.Setenv("TABLETOP_AUTH_PROVIDER", "invite")
	t.Setenv("TABLETOP_GM_PASSWORD", gmTestSecret)
	t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", "https://play.example")
	access, err := persistence.NewAccessLibrary(dir, AdministratorIDsFromEnvironment(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := FromEnvironment(access)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func inviteRequest(t *testing.T, m *Manager, cookie *http.Cookie, path, form string, want int) *httptest.ResponseRecorder {
	t.Helper()
	method := http.MethodGet
	if form != "" {
		method = http.MethodPost
	}
	r := httptest.NewRequest(method, m.origin+path, strings.NewReader(form))
	r.Header.Set("Origin", m.origin)
	r.Header.Set("Accept", "text/html")
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	mux := http.NewServeMux()
	m.RegisterRoutes(mux)
	mux.HandleFunc("GET /lobby", func(w http.ResponseWriter, r *http.Request) {
		u := CurrentUser(r)
		if !u.InvitedPlayer || u.IsAdmin || IsGM(r) || u.Name != "Morgan" {
			t.Errorf("incorrect invited player: %+v", u)
		}
	})
	w := httptest.NewRecorder()
	m.Middleware(mux).ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s got %d, want %d", method, r.URL.Path, w.Code, want)
	}
	return w
}

func TestInviteBrowserLifecycle(t *testing.T) {
	dir := t.TempDir()
	m := inviteManager(t, dir)
	inviteRequest(t, m, nil, "/lobby?gm=true", "", 303)
	inviteRequest(t, m, nil, "/login", "password=wrong", 401)
	gm := inviteRequest(t, m, nil, "/login", "password="+gmTestSecret, 303).Result().Cookies()[0]
	if gm.MaxAge != int(sessionLifetime.Seconds()) {
		t.Fatal("GM must have a short session")
	}
	page := inviteRequest(t, m, gm, "/admin/invites", "create=1", 200).Body.String()
	_, after, ok := strings.Cut(page, m.origin+"/login?invite=")
	code, _, _ := strings.Cut(after, `"`)
	if !ok || code == "" {
		t.Fatal("missing invitation URL")
	}
	page = inviteRequest(t, m, nil, "/login?invite="+code, "", 200).Body.String()
	if !strings.Contains(page, `name="name"`) || strings.Contains(page, `name="password"`) {
		t.Fatal("expected only display name")
	}
	form := "invite=" + code + "&name=+Morgan+&next=//outside.example&id=invite:gm"
	inviteRequest(t, m, nil, "/login", "invite="+code+"&name=+", 400)
	join := inviteRequest(t, m, nil, "/login", form, 303)
	player := join.Result().Cookies()[0]
	if join.Header().Get("Location") != "/lobby" || !player.HttpOnly || !player.Secure || player.SameSite != http.SameSiteLaxMode || player.MaxAge != browserCookieAge || !strings.HasPrefix(player.Name, "__Host-") {
		t.Fatal("unsafe return or unprotected browser cookie")
	}
	inviteRequest(t, m, nil, "/login", form, 403)
	inviteRequest(t, m, player, "/admin/whitelist", "", 403)
	inviteRequest(t, m, player, "/admin/invites", "create=1", 403)
	id := browserID(player.Value)
	data, err := os.ReadFile(filepath.Join(dir, "access.json"))
	if err != nil || !strings.Contains(string(data), id) || strings.Contains(string(data), player.Value) || strings.Contains(string(data), gmTestSecret) || strings.Contains(string(data), code) {
		t.Fatal("invalid durable browser record or exposed credentials")
	}
	inviteRequest(t, m, &http.Cookie{Name: player.Name, Value: id}, "/lobby", "", 303)
	inviteRequest(t, m, player, "/lobby?gm=true", "", 200)
	m = inviteManager(t, dir)
	inviteRequest(t, m, gm, "/admin/whitelist", "", 303)
	renew := inviteRequest(t, m, player, "/lobby?gm=true", "", 200).Result().Cookies()[0]
	if renew.Value != player.Value || renew.MaxAge != browserCookieAge {
		t.Fatal("browser cookie was not renewed")
	}
	gm = inviteRequest(t, m, nil, "/login", "password="+gmTestSecret, 303).Result().Cookies()[0]
	inviteRequest(t, m, gm, "/admin/whitelist/remove", "confirm=remove&member="+url.QueryEscape(id), 303)
	inviteRequest(t, m, player, "/lobby", "", 303)
	m = inviteManager(t, dir)
	if !m.RetiredBrowser(id) || m.RetiredBrowser(inviteGMID) || m.RetiredBrowser("oidc:example") {
		t.Fatal("incorrect retired identities")
	}
	inviteRequest(t, m, player, "/lobby", "", 303)
	code, err = m.config.Access.CreateInvitation(inviteGMID)
	if err != nil {
		t.Fatal(err)
	}
	second := inviteRequest(t, m, player, "/login", "invite="+code+"&name=Morgan", 303).Result().Cookies()[0]
	inviteRequest(t, m, player, "/lobby", "", 303)
	inviteRequest(t, m, second, "/auth/forget", "", 200)
	inviteRequest(t, m, second, "/auth/forget", "confirm=no", 400)
	inviteRequest(t, m, second, "/lobby", "", 200)
	forgot := inviteRequest(t, m, second, "/auth/forget", "confirm=forget&member=invite:gm", 303)
	if forgot.Result().Cookies()[0].MaxAge >= 0 || !m.config.Access.Allowed(inviteGMID) {
		t.Fatal("failed to forget only this browser")
	}
	inviteRequest(t, m, second, "/lobby", "", 303)
}

func TestRememberedPlayerCannotUseGMLabel(t *testing.T) {
	m := inviteManager(t, t.TempDir())
	for _, name := range []string{"", "GM", "gM"} {
		code, err := m.config.Access.CreateInvitation(inviteGMID)
		if err != nil {
			t.Fatal(err)
		}
		token := "fixture-" + name
		if err := m.config.Access.AdmitMember(browserID(token), name, code); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/lobby", nil)
		r.AddCookie(&http.Cookie{Name: m.sessionCookieName(), Value: token})
		if _, user := m.authenticate(r); user == nil || !user.InvitedPlayer || user.Name != "Player" {
			t.Errorf("invalid restored player attribution for %q", name)
		}
	}
}

func TestInviteNameAndLinkAreSavedTogether(t *testing.T) {
	dir := t.TempDir()
	m := inviteManager(t, dir)
	code, err := m.config.Access.CreateInvitation(inviteGMID)
	if err != nil {
		t.Fatal(err)
	}
	// At exactly full quota the ID alone fits in place of the invitation,
	// but the ID, names map and submitted name together require growth.
	info, err := os.Stat(filepath.Join(dir, "access.json"))
	if err != nil {
		t.Fatal(err)
	}
	limits, err := persistence.NewStorageLimits(dir, info.Size(), info.Size())
	if err != nil {
		t.Fatal(err)
	}
	m.config.Access, err = persistence.NewAccessLibrary(dir, []string{inviteGMID}, limits)
	if err != nil {
		t.Fatal(err)
	}
	form := "invite=" + code + "&name=Morgan"
	failed := inviteRequest(t, m, nil, "/login", form, http.StatusInsufficientStorage)
	if len(failed.Result().Cookies()) != 0 || len(m.config.Access.Members(inviteGMID)) != 0 || len(m.config.Access.Invitations(inviteGMID)) != 1 {
		t.Fatal("partial browser admission at quota")
	}
	m = inviteManager(t, dir) // Restore space and retry the original invitation.
	cookie := inviteRequest(t, m, nil, "/login", form, 303).Result().Cookies()[0]
	inviteRequest(t, inviteManager(t, dir), cookie, "/lobby", "", 200)
}

func TestFullWhitelistKeepsValidInvitation(t *testing.T) {
	dir := t.TempDir()
	var members []string
	for i := 0; i < 255; i++ {
		members = append(members, fmt.Sprintf("invite:%064x", i))
	}
	data, err := json.Marshal(map[string]any{"members": members})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "access.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	m := inviteManager(t, dir)
	gm := inviteRequest(t, m, nil, "/login", "password="+gmTestSecret, 303).Result().Cookies()[0]
	link := func() string {
		t.Helper()
		code, err := m.config.Access.CreateInvitation(inviteGMID)
		if err != nil {
			t.Fatal(err)
		}
		return "invite=" + code + "&name=Morgan"
	}
	last, pending := link(), link()
	player := inviteRequest(t, m, nil, "/login", last, 303).Result().Cookies()[0]
	inviteRequest(t, m, player, "/lobby", "", 200)
	inviteRequest(t, m, nil, "/login", last, 403) // Used links do not reveal capacity.
	full := inviteRequest(t, m, nil, "/login", pending, 409)
	admin := inviteRequest(t, m, gm, "/admin/invites", "create=1", 200)
	if !strings.Contains(full.Body.String(), "same invitation") || !strings.Contains(admin.Body.String(), "whitelist is full") || len(m.config.Access.Invitations(inviteGMID)) != 1 {
		t.Fatal("missing capacity guidance or changed pending links")
	}
	inviteRequest(t, m, gm, "/admin/whitelist/remove", "confirm=remove&member="+members[0], 303)
	inviteRequest(t, m, nil, "/login", pending, 303)
}

func TestInviteExpiryAndLoginGuards(t *testing.T) {
	m := inviteManager(t, t.TempDir())
	synctest.Test(t, func(t *testing.T) {
		code, err := m.config.Access.CreateInvitation(inviteGMID)
		if err != nil {
			t.Fatal(err)
		}
		form := "name=Morgan&invite=" + code
		for _, origin := range []string{"", "https://other.example"} {
			r := httptest.NewRequest("POST", m.origin+"/login", strings.NewReader(form))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", origin)
			if serveAuth(m, r).Code != 403 {
				t.Fatal("untrusted login accepted")
			}
		}
		access := m.config.Access
		m.config.Access = unavailableAdmission{access, persistence.ErrStorageLimit}
		if len(inviteRequest(t, m, nil, "/login", form, 507).Result().Cookies()) != 0 {
			t.Fatal("storage failure issued a cookie")
		}
		m.config.Access = access
		gm := inviteRequest(t, m, nil, "/login", "password="+gmTestSecret, 303).Result().Cookies()[0]
		player := inviteRequest(t, m, nil, "/login", form, 303).Result().Cookies()[0]
		inviteRequest(t, m, player, "/lobby", "", 200)
		time.Sleep(90 * 24 * time.Hour)
		synctest.Wait()
		inviteRequest(t, m, gm, "/admin/invites", "", 303)
		inviteRequest(t, m, player, "/lobby", "", 200)
		for range 5 {
			inviteRequest(t, m, nil, "/login", "password=wrong", 401)
		}
		inviteRequest(t, m, nil, "/login", "password=wrong", 429)
	})
}
