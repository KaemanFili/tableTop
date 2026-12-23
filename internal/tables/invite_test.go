package tables

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"tableTop/main/internal/app/model"
	"tableTop/main/internal/app/persistence"
	"tableTop/main/internal/auth"
	bundled "tableTop/main/plugins"
)

func TestInvitePlayersCanJoinButNeverManageTables(t *testing.T) {
	const origin = "https://board.example"
	const password = "example-long-password"
	for _, key := range []string{
		"TABLETOP_ADMIN_USER_IDS", "TABLETOP_GM_PASSWORD_FILE",
		"AUTH_CLIENT_ID", "AUTH_CLIENT_SECRET", "AUTH_CLIENT_SECRET_FILE", "AUTH_REDIRECT_URL",
		"OIDC_ISSUER_URL", "OIDC_DISPLAY_NAME", "OIDC_ALLOW_HTTP",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("TABLETOP_AUTH_PROVIDER", "invite")
	t.Setenv("TABLETOP_GM_PASSWORD", password)
	t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", origin)
	dir := t.TempDir()
	admins := auth.AdministratorIDsFromEnvironment()
	access, err := persistence.NewAccessLibrary(dir, admins, nil)
	if err != nil {
		t.Fatal(err)
	}
	authentication, err := auth.FromEnvironment(access)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := New(dir, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tables.pluginDirs = nil // Use the embedded plugin regardless of local installations.
	mux := http.NewServeMux()
	authentication.RegisterRoutes(mux)
	tables.RetiredBrowser = authentication.RetiredBrowser
	tables.RegisterRoutes(mux)
	handler := authentication.Middleware(mux)
	request := func(browser *cookiejar.Jar, method, path, form string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, origin+path, strings.NewReader(form))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, cookie := range browser.Cookies(r.URL) {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, status)
		}
		browser.SetCookies(r.URL, w.Result().Cookies())
		return w
	}
	gm, _ := cookiejar.New(nil)
	player, _ := cookiejar.New(nil)
	request(gm, "POST", "/login", "password="+password, http.StatusSeeOther)
	invite, err := access.CreateInvitation(admins[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"GM", "  gm  ", "G\u200bM", "G M"} {
		request(player, "POST", "/login", url.Values{"invite": {invite}, "name": {name}}.Encode(), http.StatusBadRequest)
	}
	request(player, "POST", "/login", url.Values{"invite": {invite}, "name": {"Player"}}.Encode(), http.StatusSeeOther)
	create := url.Values{"name": {"First"}, "plugin": {bundled.BuiltinPath()}}.Encode()
	request(player, "POST", "/sessions", create, http.StatusForbidden)
	path := request(gm, "POST", "/sessions", create, http.StatusSeeOther).Header().Get("Location")
	created := tables.library.All()
	if len(created) != 1 || created[0].OwnerID != admins[0] {
		t.Fatal("only the GM's session should have been created")
	}
	table := created[0]
	request(player, "POST", "/sessions/join", "code="+table.ID, http.StatusSeeOther)
	const roll = `{"requestId":"check","groups":[{"qty":1,"sides":6}]}`
	for browser, name := range map[*cookiejar.Jar]string{player: "Player", gm: "GM"} {
		result := request(browser, "POST", path+"dice/roll?gm=true", roll, http.StatusOK)
		if !strings.Contains(result.Body.String(), `"rollerName":"`+name+`"`) {
			t.Errorf("incorrect shared roll attribution for %s", name)
		}
	}
	request(player, "POST", path+"dice/roll?gm=true", `{"requestId":"check","private":true,"groups":[{"qty":1,"sides":6}]}`, http.StatusForbidden)
	request(player, "POST", path+"board/clear?gm=true", "", http.StatusForbidden)
	request(gm, "POST", path+"board/clear", "", http.StatusNoContent)

	// Even a matching owner ID in persisted data must not confer GM rights.
	members := access.Members(admins[0])
	if len(members) != 1 {
		t.Fatal("expected a single invited player")
	}
	matching, err := tables.library.CreateBound("Pending", members[0].ID, *table.PluginBinding)
	if err != nil {
		t.Fatal(err)
	}
	other := "/sessions/" + matching.ID + "/"
	request(player, "POST", other+"initialize", "", http.StatusForbidden)
	request(player, "GET", other+"delete", "", http.StatusForbidden)
	request(player, "POST", other+"delete", "confirm=delete", http.StatusForbidden)

	checkAccounts := func(page string) (string, string) {
		t.Helper()
		playerHTML := request(player, "GET", page, "", http.StatusOK).Body.String()
		gmHTML := request(gm, "GET", page, "", http.StatusOK).Body.String()
		const forget = `href="/auth/forget">Forget this browser</a>`
		const logout = `action="/auth/logout"`
		if !strings.Contains(playerHTML, forget) || strings.Contains(playerHTML, logout) {
			t.Errorf("wrong player account controls on %s", page)
		}
		if !strings.Contains(gmHTML, logout) || strings.Contains(gmHTML, forget) {
			t.Errorf("wrong GM account controls on %s", page)
		}
		return playerHTML, gmHTML
	}
	checkAccounts("/preferences")
	checkAccounts(path)
	playerLobby, gmLobby := checkAccounts("/lobby")
	if !strings.Contains(playerLobby, `action="/sessions/join"`) || !strings.Contains(gmLobby, `action="/sessions"`) || !strings.Contains(gmLobby, path+"delete") {
		t.Error("missing player join or GM controls")
	}
	for _, control := range []string{`action="/sessions"`, "lobby-role-gm", "/delete", "/initialize", "/admin/"} {
		if strings.Contains(playerLobby, control) {
			t.Errorf("player lobby contains %s", control)
		}
	}

	if err := tables.initialize(matching.ID); err != nil {
		t.Fatal(err)
	}
	board := request(player, "GET", other+"?gm=true", "", http.StatusOK).Body.String()
	if !strings.Contains(board, `data-gm="false"`) || strings.Contains(board, `id="gm-button"`) {
		t.Error("matching owner ID elevated invited player")
	}
	request(player, "POST", other+"board/clear?gm=true", "", http.StatusForbidden)

	// At capacity an active browser is protected, but its unusable seat
	// can be reused after revocation without evicting provider accounts.
	for i := 2; i < model.MaxTabletopMembers; i++ {
		if _, err := tables.library.Join(table.ID, fmt.Sprintf("oidc:%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	guest, _ := cookiejar.New(nil)
	invite, err = access.CreateInvitation(admins[0])
	if err != nil {
		t.Fatal(err)
	}
	request(guest, "POST", "/login", "invite="+invite+"&name=Player", 303)
	request(guest, "POST", "/sessions/join", "code="+table.ID, 409)
	request(player, "POST", "/auth/forget", "confirm=forget", 303)
	request(guest, "POST", "/sessions/join", "code="+table.ID, 303)
	updated, ok := tables.library.ByID(table.ID)
	if !ok || updated.HasMember(members[0].ID) || !updated.HasMember(admins[0]) || !updated.HasMember("oidc:2") || len(updated.Members) != model.MaxTabletopMembers {
		t.Fatal("expected only retired browser seat to be replaced")
	}
}
