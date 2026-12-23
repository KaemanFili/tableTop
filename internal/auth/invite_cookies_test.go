package auth

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInviteCookiesAcrossPorts(t *testing.T) {
	for _, host := range []string{"http://127.0.0.1", "https://play.example"} {
		t.Run(host, func(t *testing.T) {
			jar, err := cookiejar.New(nil)
			if err != nil {
				t.Fatal(err)
			}
			open := func(dir, port string) *Manager {
				t.Helper()
				access := inviteManager(t, dir).config.Access
				t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", host+port)
				m, err := FromEnvironment(access)
				if err != nil {
					t.Fatal(err)
				}
				return m
			}
			request := func(m *Manager, path, form string, want int) []*http.Cookie {
				t.Helper()
				method := http.MethodGet
				if form != "" {
					method = http.MethodPost
				}
				r := httptest.NewRequest(method, m.origin+path, strings.NewReader(form))
				r.Header.Set("Origin", m.origin)
				r.Header.Set("Accept", "text/html")
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				for _, c := range jar.Cookies(r.URL) {
					r.AddCookie(c)
				}
				w := serveAuth(m, r)
				if w.Code != want {
					t.Fatalf("%s %s got %d, want %d", method, r.URL, w.Code, want)
				}
				jar.SetCookies(r.URL, w.Result().Cookies())
				return jar.Cookies(r.URL)
			}

			dir := t.TempDir()
			a, b := open(dir, ":18080"), open(t.TempDir(), ":19080")
			for _, m := range []*Manager{a, b} {
				code, err := m.config.Access.CreateInvitation(inviteGMID)
				if err != nil {
					t.Fatal(err)
				}
				request(m, "/login", "name=Morgan&invite="+code, 303)
			}

			// The confirmation page requires an invited player and renews their cookie.
			a = open(dir, ":18080")
			request(a, "/auth/forget", "", 200)
			request(b, "/auth/forget", "", 200)
			if left := request(a, "/auth/forget", "confirm=forget", 303); len(left) != 1 {
				t.Fatalf("forget left %d cookies, want only the other port's cookie", len(left))
			}
			request(a, "/auth/forget", "", 303)
			request(b, "/auth/forget", "", 200)
		})
	}
}
