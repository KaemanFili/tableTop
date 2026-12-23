package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/time/rate"

	"tableTop/main/internal/app/persistence"
)

type unavailableAdmission struct {
	Access
	err error
}

func (a unavailableAdmission) AdmitMember(id, name, code string) error { return a.err }

func TestInvitationOAuthFlowAndAdminAuthorization(t *testing.T) {
	manager, mux := testManager(t)
	// Exercise the admission matrix without exhausting the shared OAuth burst.
	manager.loginLimiter = rate.NewLimiter(rate.Inf, 0)
	access, _ := persistence.NewAccessLibrary(t.TempDir(), []string{"admin"}, nil)
	manager.config.Access = access
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" {
			r.ParseForm()
			json.NewEncoder(w).Encode(map[string]string{"access_token": r.Form.Get("code"), "token_type": "Bearer"})
		} else {
			id := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			json.NewEncoder(w).Encode(map[string]string{"id": id, "username": id})
		}
	}))
	defer provider.Close()
	manager.oauth.Endpoint.TokenURL = provider.URL + "/token"
	manager.provider.(*discordProvider).userURL = provider.URL + "/me"
	handler := manager.Middleware(mux)
	login := func(id, invite string, status int) *http.Cookie {
		t.Helper()
		page := httptest.NewRecorder()
		handler.ServeHTTP(page, httptest.NewRequest("GET", "/login?invite="+url.QueryEscape(invite), nil))
		if invite != "" && !strings.Contains(page.Body.String(), invite) {
			t.Fatal("invitation lost before OAuth login")
		}
		start := httptest.NewRecorder()
		handler.ServeHTTP(start, httptest.NewRequest("GET", manager.loginPath+"?invite="+url.QueryEscape(invite), nil))
		if start.Code != http.StatusFound || len(start.Result().Cookies()) == 0 {
			t.Fatalf("OAuth start failed: %d", start.Code)
		}
		target, _ := url.Parse(start.Header().Get("Location"))
		if target.Query().Get("invite") != "" {
			t.Fatal("server invitation leaked to provider")
		}
		callback := httptest.NewRequest("GET", manager.callbackPath+"?code="+id+"&state="+target.Query().Get("state"), nil)
		callback.AddCookie(start.Result().Cookies()[0])
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, callback)
		if result.Code != status {
			t.Fatalf("%s callback: %d %s", id, result.Code, result.Body.String())
		}
		if status >= 500 || status == http.StatusConflict {
			body := result.Body.String()
			if !strings.Contains(body, "same invitation link") || strings.Contains(body, "private-detail") || strings.Contains(body, invite) {
				t.Fatal("admission failure lacked safe retry instructions")
			}
		}
		for _, cookie := range result.Result().Cookies() {
			if cookie.Name == sessionCookie {
				return cookie
			}
		}
		if status == 303 {
			t.Fatal("admitted user has no session")
		}
		return nil
	}
	if cookie := login("stranger", "", 403); cookie != nil {
		t.Fatal("uninvited user got session")
	}
	admin := login("admin", "", 303)
	code, _ := access.CreateInvitation("admin")
	for _, test := range []struct {
		err    error
		status int
	}{
		{persistence.ErrWhitelistFull, http.StatusConflict},
		{fmt.Errorf("private-detail: %w", persistence.ErrStorageLimit), http.StatusInsufficientStorage},
		{errors.New("private-detail"), http.StatusInternalServerError},
	} {
		manager.config.Access = unavailableAdmission{access, test.err}
		if login("player", code, test.status) != nil || access.Allowed("player") {
			t.Fatal("admission failure created a login")
		}
	}
	manager.config.Access = access
	player := login("player", code, 303)
	login("replay", code, 403)
	login("player", "", 303)
	for _, test := range []struct {
		cookie *http.Cookie
		status int
	}{{admin, 200}, {player, 403}} {
		for _, method := range []string{"GET", "POST"} {
			request := httptest.NewRequest(method, "/admin/invites", nil)
			request.AddCookie(test.cookie)
			result := httptest.NewRecorder()
			handler.ServeHTTP(result, request)
			if result.Code != test.status {
				t.Fatalf("%s admin route: %d", method, result.Code)
			}
			if test.cookie == admin && !strings.Contains(result.Body.String(), "24 hours") {
				t.Fatal("admin page missing invitation lifetime")
			}
		}
	}
	spare, err := access.CreateInvitation("admin")
	if err != nil {
		t.Fatal(err)
	}
	remove := httptest.NewRequest("POST", "/admin/whitelist/remove", strings.NewReader("member=player&confirm=remove"))
	remove.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	remove.AddCookie(admin)
	result := httptest.NewRecorder()
	handler.ServeHTTP(result, remove)
	if result.Code != http.StatusSeeOther || access.Allowed("player") {
		t.Fatal("removal failed")
	}
	login("player", spare, http.StatusForbidden)
	login("other", spare, http.StatusSeeOther)
	fresh, err := access.CreateInvitation("admin")
	if err != nil {
		t.Fatal(err)
	}
	login("player", fresh, http.StatusSeeOther)
}
