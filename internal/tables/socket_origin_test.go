package tables

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"tableTop/main/internal/handlers"
)

func TestTableOriginConstructorRejectsNil(t *testing.T) {
	if manager, err := NewWithStoreAndOriginPolicy(t.TempDir(), "../..", nil, nil); err == nil || manager != nil {
		t.Fatalf("nil policy returned manager=%v error=%v", manager != nil, err)
	}
}

func tableOriginHeaders(t *testing.T, f tableTestFixture, client *http.Client, origins ...string) http.Header {
	t.Helper()
	headers := http.Header{}
	if origins != nil {
		headers["Origin"] = origins
	}
	if client != nil && client.Jar != nil {
		u, err := url.Parse(f.serverURL)
		if err != nil {
			t.Fatal(err)
		}
		for _, cookie := range client.Jar.Cookies(u) {
			headers.Add("Cookie", cookie.String())
		}
	}
	return headers
}

func assertTableOriginHandshake(t *testing.T, f tableTestFixture, path string, headers http.Header, status int) {
	t.Helper()
	conn, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.serverURL, "http")+path, headers)
	if response != nil {
		defer response.Body.Close()
	}
	if conn != nil {
		defer conn.Close()
	}
	if response == nil || response.StatusCode != status {
		t.Fatalf("handshake response=%v error=%v, want status %d", response, err, status)
	}
	if status == http.StatusSwitchingProtocols {
		if err != nil || conn == nil {
			t.Fatalf("allowed handshake connection=%v error=%v", conn != nil, err)
		}
	} else if err == nil || conn != nil {
		t.Fatalf("rejected handshake connection=%v error=%v", conn != nil, err)
	}
}

func TestAuthenticatedTableSocketOrigins(t *testing.T) {
	policy, err := handlers.NewOriginPolicy("https://board.example,https://alias.example:8443", false)
	if err != nil {
		t.Fatal(err)
	}
	f := newTableTestFixtureWithOriginPolicy(t, policy)
	owner, member, stranger := f.login("owner"), f.login("member"), f.login("stranger")
	for _, name := range []string{"First", "Second"} {
		t.Run(name, func(t *testing.T) {
			session := f.createSession(t, owner, name)
			f.joinSession(member, session)
			for _, route := range []string{"ws/updateServer", "ws/updatePosForClients", "ws/updateUnitsForClients"} {
				t.Run(route, func(t *testing.T) {
					for _, test := range []struct {
						name    string
						client  *http.Client
						origins []string
						status  int
					}{
						{"owner HTTPS over backend HTTP", owner, []string{"https://board.example"}, 101},
						{"member HTTPS", member, []string{"https://board.example"}, 101},
						{"alias", member, []string{"https://alias.example:8443"}, 101},
						{"absent", member, nil, 101},
						{"HTTP", member, []string{"http://board.example"}, 403},
						{"unlisted", member, []string{"https://foreign.example"}, 403},
						{"repeated", member, []string{"https://board.example", "https://board.example"}, 403},
						{"empty", member, []string{""}, 403},
						{"nonmember approved", stranger, []string{"https://board.example"}, 403},
						{"nonmember absent", stranger, nil, 403},
						{"anonymous approved", nil, []string{"https://board.example"}, 401},
						{"anonymous absent", nil, nil, 401},
					} {
						t.Run(test.name, func(t *testing.T) {
							headers := tableOriginHeaders(t, f, test.client, test.origins...)
							assertTableOriginHandshake(t, f, session.path+route, headers, test.status)
						})
					}
					spoofed := tableOriginHeaders(t, f, member, "https://foreign.example")
					spoofed.Set("X-Forwarded-Host", "board.example")
					spoofed.Set("X-Forwarded-Proto", "https")
					assertTableOriginHandshake(t, f, session.path+route, spoofed, 403)
				})
			}
		})
	}
}

func TestAuthenticatedSocketOriginRecoveryAndRevocation(t *testing.T) {
	policy, err := handlers.NewOriginPolicy("https://board.example", false)
	if err != nil {
		t.Fatal(err)
	}
	f := newTableTestFixtureWithOriginPolicy(t, policy)
	owner := f.login("owner")
	session := f.createSession(t, owner, "Recovery")
	for _, route := range []string{"ws/updateServer", "ws/updatePosForClients", "ws/updateUnitsForClients"} {
		t.Run(route, func(t *testing.T) {
			for range 100 {
				assertTableOriginHandshake(t, f, session.path+route, tableOriginHeaders(t, f, owner, "https://foreign.example"), 403)
			}
			assertTableOriginHandshake(t, f, session.path+route, tableOriginHeaders(t, f, owner, "https://board.example"), 101)
		})
	}
	savedHeaders := tableOriginHeaders(t, f, owner, "https://board.example")
	conn, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.serverURL, "http")+session.path+"ws/updateServer", savedHeaders)
	if response != nil {
		response.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	f.request(owner, "POST", "/auth/logout", "", http.StatusSeeOther)
	conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("logged-out strict-origin connection remained open")
	}
	assertTableOriginHandshake(t, f, session.path+"ws/updateServer", savedHeaders, 401)
}

func TestOriginPolicyPlayerCannotElevateGM(t *testing.T) {
	policy, err := handlers.NewOriginPolicy("https://board.example", false)
	if err != nil {
		t.Fatal(err)
	}
	f := newTableTestFixtureWithOriginPolicy(t, policy)
	owner, player := f.login("owner"), f.login("player")
	session := f.createSession(t, owner, "Roles")
	f.joinSession(player, session)
	socket := f.connect(player, session.path)
	if err := socket.WriteJSON(map[string]any{"type": "fogMark", "id": "1", "mode": "paint", "width": 2, "points": []map[string]int{{"x": 1, "y": 1}}, "generation": 0}); err != nil {
		t.Fatal(err)
	}
	if err := socket.WriteJSON(map[string]any{"type": "rulerChanged", "start": map[string]int{"x": 1, "y": 1}, "end": map[string]int{"x": 2, "y": 2}, "generation": 0}); err != nil {
		t.Fatal(err)
	}
	var event map[string]any
	if err := socket.ReadJSON(&event); err != nil || event["type"] != "rulerChanged" {
		t.Fatalf("player changed fog with strict-origin policy: %v %v", event, err)
	}
}
