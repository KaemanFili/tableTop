package tables

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"tableTop/main/internal/app/model"
	"tableTop/main/internal/app/persistence"
	"tableTop/main/internal/auth"
	"tableTop/main/internal/handlers"
	"tableTop/main/internal/plugins"
	bundled "tableTop/main/plugins"
)

type cleanupFailureStore struct {
	err    error
	scopes []string
}

func (*cleanupFailureStore) Maps(string) persistence.DocumentStore[model.MapDefinition]   { return nil }
func (*cleanupFailureStore) Units(string) persistence.DocumentStore[model.UnitDefinition] { return nil }
func (s *cleanupFailureStore) DeleteScope(scope string) error {
	s.scopes = append(s.scopes, scope)
	return s.err
}

type discordTransport struct{}

func (discordTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	var body string
	if strings.HasSuffix(request.URL.Path, "/token") {
		data, _ := io.ReadAll(request.Body)
		form, _ := url.ParseQuery(string(data))
		body = fmt.Sprintf(`{"access_token":%q,"token_type":"Bearer"}`, form.Get("code"))
	} else {
		id := strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer ")
		body = fmt.Sprintf(`{"id":%q,"username":%q}`, id, id)
		if id == "owner" {
			body = `{"id":"owner","username":"owner","avatar":"0123456789abcdef0123456789abcdef"}`
		}
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
}

type testSession struct{ path, id string }

func (f tableTestFixture) createSession(t *testing.T, client *http.Client, name string) testSession {
	t.Helper()
	response, _ := f.request(client, "POST", "/sessions", url.Values{"name": {name}, "plugin": {bundled.BuiltinPath()}}.Encode(), http.StatusSeeOther)
	path := response.Header.Get("Location")
	return testSession{path, strings.Split(path, "/")[2]}
}

func (f tableTestFixture) joinSession(client *http.Client, session testSession) {
	f.request(client, "POST", "/sessions/join", "code="+session.id, http.StatusSeeOther)
}

func TestSessionCreatorGetsGMRoleAndRequestPrefix(t *testing.T) {
	f := newTableTestFixture(t)
	owner := f.login("owner")
	session := f.createSession(t, owner, "First")
	_, html := f.request(owner, "GET", session.path, "", http.StatusOK)
	for _, expected := range []string{`data-gm="true"`, `hx-get="` + session.path + `loadExistingUnits"`, `data-session-prefix="` + strings.TrimSuffix(session.path, "/") + `"`} {
		if !strings.Contains(html, expected) {
			t.Fatalf("board is missing %s", expected)
		}
	}
}

func TestNonmemberIsOfferedSessionJoinCode(t *testing.T) {
	f := newTableTestFixture(t)
	session := f.createSession(t, f.login("owner"), "First")
	response, _ := f.request(f.login("player"), "GET", session.path, "", http.StatusSeeOther)
	if !strings.Contains(response.Header.Get("Location"), "invite="+session.id) {
		t.Fatal("nonmember was not offered the join code")
	}
}

func TestJoinedPlayerCannotElevateGMRole(t *testing.T) {
	f := newTableTestFixture(t)
	owner, player := f.login("owner"), f.login("player")
	session := f.createSession(t, owner, "First")
	f.joinSession(player, session)
	_, html := f.request(player, "GET", session.path+"?gm=true", "", http.StatusOK)
	if !strings.Contains(html, `data-gm="false"`) || strings.Contains(html, `id="gm-button"`) {
		t.Fatal("query flag elevated player role")
	}
	f.request(player, "POST", session.path+"board/clear?gm=true", "", http.StatusForbidden)
	f.request(owner, "POST", session.path+"board/clear", "", http.StatusNoContent)
}

func TestNonmembersCannotReadOrChangeBoardContent(t *testing.T) {
	f := newTableTestFixture(t)
	session := f.createSession(t, f.login("owner"), "First")
	stranger := f.login("stranger")
	f.request(stranger, "GET", session.path+"loadExistingUnits", "", http.StatusForbidden)
	f.request(stranger, "POST", session.path+"unit?unitID="+plugins.StableID("builtin", "unit", "knight")+"", "", http.StatusForbidden)
}

func TestSessionTokensAndArtworkAreIsolated(t *testing.T) {
	f := newTableTestFixture(t)
	owner := f.login("owner")
	first, second := f.createSession(t, owner, "First"), f.createSession(t, owner, "Second")
	knight := plugins.StableID("builtin", "unit", "knight")
	f.request(owner, "POST", first.path+"unit?unitID="+knight, "", http.StatusOK)
	_, firstUnits := f.request(owner, "GET", first.path+"loadExistingUnits", "", http.StatusOK)
	_, secondUnits := f.request(owner, "GET", second.path+"loadExistingUnits", "", http.StatusOK)
	if !strings.Contains(firstUnits, `class="unit"`) || strings.Contains(secondUnits, `class="unit"`) {
		t.Fatal("tokens crossed session boundaries")
	}
	if !strings.Contains(firstUnits, `src="`+first.path+`images/`+knight+`"`) {
		t.Fatal("token artwork is not scoped to its session")
	}
	f.request(owner, "GET", first.path+"images/"+knight, "", http.StatusOK)
}

func TestDiceBroadcastsStayWithinSession(t *testing.T) {
	f := newTableTestFixture(t)
	owner := f.login("owner")
	first, second := f.createSession(t, owner, "First"), f.createSession(t, owner, "Second")
	firstSocket, secondSocket := f.connect(owner, first.path), f.connect(owner, second.path)
	for _, test := range []struct {
		session testSession
		socket  *websocket.Conn
		id      string
	}{{first, firstSocket, "first"}, {second, secondSocket, "second"}} {
		roll := fmt.Sprintf(`{"requestId":%q,"groups":[{"qty":1,"sides":6,"modifier":0}]}`, test.id)
		f.request(owner, "POST", test.session.path+"dice/roll", roll, http.StatusOK)
		var event map[string]any
		if err := test.socket.ReadJSON(&event); err != nil || event["type"] != "diceRolled" || event["requestId"] != test.id || event["rollerName"] != "owner" {
			t.Fatalf("wrong session broadcast: %v %v", event, err)
		}
	}
}

func TestPlayerSocketCannotPaintFogThroughGMQuery(t *testing.T) {
	f := newTableTestFixture(t)
	owner, player := f.login("owner"), f.login("player")
	session := f.createSession(t, owner, "First")
	f.joinSession(player, session)
	socket := f.connect(player, session.path)
	if err := socket.WriteJSON(map[string]any{"type": "fogMark", "id": "1", "mode": "paint", "width": 2, "points": []map[string]int{{"x": 1, "y": 1}}, "generation": 0}); err != nil {
		t.Fatal(err)
	}
	// Messages on this socket are processed in order. Receiving the allowed
	// ruler confirms the server has already handled the forbidden fog message.
	if err := socket.WriteJSON(map[string]any{"type": "rulerChanged", "start": map[string]int{"x": 1, "y": 1}, "end": map[string]int{"x": 2, "y": 2}, "generation": 0}); err != nil {
		t.Fatal(err)
	}
	var event map[string]any
	if err := socket.ReadJSON(&event); err != nil || event["type"] != "rulerChanged" {
		t.Fatalf("player socket changed fog: %v %v", event, err)
	}
}

func TestSessionOwnershipAndMembershipSurviveRestart(t *testing.T) {
	f := newTableTestFixture(t)
	owner, player := f.login("owner"), f.login("player")
	session := f.createSession(t, owner, "First")
	f.joinSession(player, session)
	reloaded, err := New(f.dir, f.assets)
	if err != nil {
		t.Fatal(err)
	}
	table, exists := reloaded.library.ByID(session.id)
	if !exists || table.OwnerID != "owner" || !table.HasMember("player") {
		t.Fatal("session membership did not persist")
	}
}

func TestLogoutRequiresSignInToReopenSession(t *testing.T) {
	f := newTableTestFixture(t)
	owner := f.login("owner")
	session := f.createSession(t, owner, "First")
	f.request(owner, "POST", "/auth/logout", "", http.StatusSeeOther)
	f.request(owner, "GET", session.path, "", http.StatusSeeOther)
}

type tableTestFixture struct {
	serverURL      string
	authentication *auth.Manager
	manager        *Manager
	dir, assets    string
	login          func(string) *http.Client
	request        func(*http.Client, string, string, string, int) (*http.Response, string)
	connect        func(*http.Client, string, ...bool) *websocket.Conn
}

func newTableTestFixture(t *testing.T, access ...auth.Access) tableTestFixture {
	t.Helper()
	return newTableTestFixtureWithOriginPolicy(t, nil, access...)
}

func newTableTestFixtureWithOriginPolicy(t *testing.T, policy handlers.OriginPolicy, access ...auth.Access) tableTestFixture {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	assets := filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
	dir := t.TempDir()
	var tables *Manager
	var err error
	if policy == nil {
		tables, err = New(dir, assets)
	} else {
		tables, err = NewWithStoreAndOriginPolicy(dir, assets, nil, policy)
	}
	if err != nil {
		t.Fatal(err)
	}
	// Use only the embedded pack unless a test installs additional versions.
	tables.pluginDirs = nil
	var enrollment auth.Access
	if len(access) > 0 {
		enrollment = access[0]
	}
	authentication, err := auth.New(auth.Config{Access: enrollment, ClientID: "client", ClientSecret: "test-secret", RedirectURL: "http://localhost:18080/auth/discord/callback", HTTPClient: &http.Client{Transport: discordTransport{}, Timeout: time.Second}})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	tables.RegisterRoutes(mux)
	authentication.RegisterRoutes(mux)
	server := httptest.NewServer(authentication.Middleware(mux))
	t.Cleanup(server.Close)
	login := func(id string) *http.Client {
		t.Helper()
		jar, _ := cookiejar.New(nil)
		client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 5 * time.Second}
		response, err := client.Get(server.URL + "/auth/discord/login")
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		target, _ := url.Parse(response.Header.Get("Location"))
		response, err = client.Get(server.URL + "/auth/discord/callback?code=" + id + "&state=" + target.Query().Get("state"))
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 303 {
			t.Fatal("sign-in failed")
		}
		return client
	}
	request := func(client *http.Client, method, path, body string, status int) (*http.Response, string) {
		t.Helper()
		r, _ := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != status {
			t.Fatalf("%s %s status %d, want %d: %s", method, path, response.StatusCode, status, data)
		}
		return response, string(data)
	}
	connect := func(client *http.Client, path string, presence ...bool) *websocket.Conn {
		t.Helper()
		u, _ := url.Parse(server.URL)
		cookies := client.Jar.Cookies(u)
		var cookieHeader []string
		for _, cookie := range cookies {
			cookieHeader = append(cookieHeader, cookie.Name+"="+cookie.Value)
		}
		query := "?gm=true"
		if len(presence) > 0 && presence[0] {
			query += "&presence=true"
		}
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+path+"ws/updateUnitsForClients"+query, http.Header{"Cookie": {strings.Join(cookieHeader, "; ")}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		var initial map[string]any
		if err := conn.ReadJSON(&initial); err != nil || initial["type"] != "rulerSession" {
			t.Fatalf("socket session: %v %v", initial, err)
		}
		return conn
	}
	return tableTestFixture{serverURL: server.URL, manager: tables, dir: dir, assets: assets, login: login, request: request, connect: connect, authentication: authentication}
}

func TestTabletopDeleteControlsAreLimitedToOwner(t *testing.T) {
	f := newTableTestFixture(t)
	owner, player, stranger := f.login("owner"), f.login("player"), f.login("stranger")
	first, second := f.createSession(t, owner, "First"), f.createSession(t, player, "Second")
	f.joinSession(player, first)
	_, html := f.request(owner, "GET", "/lobby", "", http.StatusOK)
	if !strings.Contains(html, first.path+"delete") || strings.Contains(html, second.path+"delete") {
		t.Fatal("delete links are not limited to owned tabletops")
	}
	f.request(player, "GET", first.path+"delete", "", http.StatusForbidden)
	f.request(player, "POST", first.path+"delete", "confirm=delete", http.StatusForbidden)
	f.request(stranger, "POST", first.path+"delete", "confirm=delete", http.StatusForbidden)
}

func TestTabletopDeletionRequiresConfirmation(t *testing.T) {
	f := newTableTestFixture(t)
	owner := f.login("owner")
	session := f.createSession(t, owner, "First")
	f.request(owner, "POST", session.path+"delete", "", http.StatusBadRequest)
	f.request(owner, "GET", session.path+"delete", "", http.StatusOK)
	if _, exists := f.manager.library.ByID(session.id); !exists {
		t.Fatal("confirmation page deleted tabletop")
	}
}

func TestTabletopDeletionRemovesFilesAndDisconnectsOnlyItsPlayers(t *testing.T) {
	f := newTableTestFixture(t)
	owner := f.login("owner")
	first, second := f.createSession(t, owner, "First"), f.createSession(t, owner, "Second")
	firstSocket, secondSocket := f.connect(owner, first.path), f.connect(owner, second.path)
	firstFile, secondFile := f.addArtwork(t, first), f.addArtwork(t, second)
	response, _ := f.request(owner, "POST", first.path+"delete", "confirm=delete", http.StatusSeeOther)
	if response.Header.Get("Location") != "/lobby" {
		t.Fatal("deletion did not return to lobby")
	}
	var event map[string]any
	if err := firstSocket.ReadJSON(&event); err == nil {
		t.Fatal("deleted tabletop kept socket connected")
	}
	if _, err := os.Stat(filepath.Dir(firstFile)); !os.IsNotExist(err) {
		t.Fatal("deleted tabletop retained files")
	}
	if _, err := os.Stat(secondFile); err != nil {
		t.Fatal("another tabletop lost artwork")
	}
	f.request(owner, "GET", first.path, "", http.StatusNotFound)
	f.request(owner, "GET", second.path, "", http.StatusOK)
	f.request(owner, "POST", second.path+"dice/roll", `{"requestId":"survivor","groups":[{"qty":1,"sides":6,"modifier":0}]}`, http.StatusOK)
	if err := secondSocket.ReadJSON(&event); err != nil || event["requestId"] != "survivor" {
		t.Fatal("another tabletop lost its socket")
	}
	reloaded, err := New(f.dir, f.assets)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := reloaded.library.ByID(first.id); exists {
		t.Fatal("deleted tabletop returned after restart")
	}
}

func TestPendingTabletopDeletionCanBeRetriedAfterRestart(t *testing.T) {
	f := newTableTestFixture(t)
	owner, player := f.login("owner"), f.login("player")
	session := f.createSession(t, owner, "First")
	f.joinSession(player, session)
	f.request(owner, "GET", session.path, "", http.StatusOK)
	artwork := f.addArtwork(t, session)
	cleanup := &cleanupFailureStore{err: errors.New("database unavailable")}
	f.manager.store = cleanup
	f.request(owner, "POST", session.path+"delete", "confirm=delete", http.StatusInternalServerError)
	f.request(owner, "GET", session.path, "", http.StatusNotFound)
	f.request(player, "POST", "/sessions/join", "code="+session.id, http.StatusBadRequest)
	_, html := f.request(owner, "GET", "/lobby", "", http.StatusOK)
	if !strings.Contains(html, "Retry deletion") {
		t.Fatal("owner has no cleanup retry action")
	}
	_, html = f.request(player, "GET", "/lobby", "", http.StatusOK)
	if strings.Contains(html, session.id) {
		t.Fatal("pending tabletop remains in player lobby")
	}
	if _, err := os.Stat(artwork); err != nil {
		t.Fatal("failed database cleanup removed artwork")
	}
	reloaded, err := NewWithStore(f.dir, f.assets, cleanup)
	if err != nil {
		t.Fatal(err)
	}
	if table, exists := reloaded.library.ByID(session.id); !exists || !table.Deleting {
		t.Fatal("deletion intent did not survive restart")
	}
	// Serve the reloaded manager with the existing signed-in user.
	mux := http.NewServeMux()
	reloaded.RegisterRoutes(mux)
	server := httptest.NewServer(f.authentication.Middleware(mux))
	defer server.Close()
	cleanup.err = nil
	response, err := owner.PostForm(server.URL+session.path+"delete", url.Values{"confirm": {"delete"}})
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("retry returned %d", response.StatusCode)
	}
	if _, exists := reloaded.library.ByID(session.id); exists {
		t.Fatal("retry did not finish deletion")
	}
	if len(cleanup.scopes) != 2 || cleanup.scopes[0] != session.id || cleanup.scopes[1] != session.id {
		t.Fatal("cleanup used the wrong scope")
	}
}

func (f tableTestFixture) addArtwork(t *testing.T, session testSession) string {
	t.Helper()
	path := filepath.Join(f.dir, "sessions", session.id, "artwork.png")
	if err := os.WriteFile(path, []byte("artwork"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWhitelistRemovalEndsAllLoginsWithoutDeletingTables(t *testing.T) {
	root := t.TempDir()
	limits, err := persistence.NewStorageLimits(root, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	access, err := persistence.NewAccessLibrary(root, []string{"admin"}, limits)
	if err != nil {
		t.Fatal(err)
	}
	admit := func() {
		t.Helper()
		invite, err := access.CreateInvitation("admin")
		if err != nil || access.Admit("owner", invite) != nil {
			t.Fatal("could not admit owner")
		}
	}
	admit()
	// An outstanding link requires a removal cutoff. Fill storage before
	// login so even the owner's optional display name cannot be written.
	if _, err := access.CreateInvitation("admin"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, "access.json"))
	if err != nil {
		t.Fatal(err)
	}
	filler := filepath.Join(root, "filler")
	if err := os.WriteFile(filler, make([]byte, 4096-info.Size()), 0600); err != nil {
		t.Fatal(err)
	}
	f := newTableTestFixture(t, access)
	admin, owner, second := f.login("admin"), f.login("owner"), f.login("owner")
	table := f.createSession(t, owner, "Keep this table")
	sockets := []*websocket.Conn{f.connect(owner, table.path), f.connect(second, table.path)}
	const list = "/admin/whitelist"
	const remove = list + "/remove"
	const form = "member=owner&confirm=remove"
	_, adminLobby := f.request(admin, "GET", "/lobby", "", http.StatusOK)
	_, ownerLobby := f.request(owner, "GET", "/lobby", "", http.StatusOK)
	if !strings.Contains(adminLobby, list) || strings.Contains(ownerLobby, list) {
		t.Fatal("whitelist link should be admin-only")
	}
	_, page := f.request(admin, "GET", list, "", http.StatusOK)
	if !strings.Contains(page, `value="owner"`) || !strings.Contains(page, `action="`+remove+`"`) {
		t.Fatal("owner missing from whitelist")
	}
	f.request(owner, "GET", list+"?gm=true", "", http.StatusForbidden)
	f.request(owner, "POST", remove, form, http.StatusForbidden)
	f.request(admin, "POST", remove, "member=owner", http.StatusBadRequest)
	f.request(admin, "POST", remove, "member=admin&confirm=remove", http.StatusConflict)
	f.request(admin, "POST", remove, form, http.StatusSeeOther)
	for _, conn := range sockets {
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				if os.IsTimeout(err) {
					t.Fatal("removed member's board socket remained open")
				}
				break
			}
		}
	}
	_, page = f.request(admin, "GET", list, "", http.StatusOK)
	if strings.Contains(page, `value="owner"`) || access.Allowed("owner") {
		t.Fatal("member retained admission")
	}
	if err := os.Remove(filler); err != nil {
		t.Fatal(err)
	}
	admit()
	for _, old := range []*http.Client{owner, second} {
		f.request(old, "POST", "/sessions", "", http.StatusUnauthorized)
	}
	_, board := f.request(f.login("owner"), "GET", table.path, "", http.StatusOK)
	if !strings.Contains(board, `data-gm="true"`) {
		t.Fatal("re-admission did not preserve table ownership")
	}
}

func TestAdminCanDeleteAnyTabletopFromLobby(t *testing.T) {
	access, err := persistence.NewAccessLibrary(t.TempDir(), []string{"admin"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	invite, err := access.CreateInvitation("admin")
	if err != nil {
		t.Fatal(err)
	}
	if err := access.Admit("owner", invite); err != nil {
		t.Fatal(err)
	}
	f := newTableTestFixture(t, access)
	owner, admin := f.login("owner"), f.login("admin")
	active := f.createSession(t, owner, "Active")
	pending, err := f.manager.library.CreateBound("Pending", "owner", model.PluginBinding{PluginID: "builtin", Version: bundled.BuiltinVersion, Fingerprint: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	deleting := f.createSession(t, owner, "Deleting")
	if err := f.manager.library.BeginDelete(deleting.id, "owner"); err != nil {
		t.Fatal(err)
	}
	_, html := f.request(admin, "GET", "/lobby", "", http.StatusOK)
	if !strings.Contains(html, "All tabletops") {
		t.Fatal("admin lobby does not show all tabletops")
	}
	for _, id := range []string{active.id, pending.ID, deleting.id} {
		path := "/sessions/" + id + "/delete"
		if !strings.Contains(html, path) {
			t.Fatalf("admin lobby is missing delete link for %s", id)
		}
		f.request(admin, "GET", path, "", http.StatusOK)
		f.request(admin, "POST", path, "", http.StatusBadRequest)
		f.request(admin, "POST", path, "confirm=delete", http.StatusSeeOther)
		if _, exists := f.manager.library.ByID(id); exists {
			t.Fatalf("admin deletion retained tabletop %s", id)
		}
	}
	_, html = f.request(owner, "GET", "/lobby", "", http.StatusOK)
	if strings.Contains(html, active.id) {
		t.Fatal("deleted tabletop remains in owner's lobby")
	}
}
