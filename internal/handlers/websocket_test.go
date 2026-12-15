package handlers

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"tableTop/main/internal/app/model"
)

func TestPositionBroadcastStopsAndRestarts(t *testing.T) {
	ws := NewWebSocketHandler(model.NewState())
	ws.StartPositionBroadcast()
	mux := http.NewServeMux()
	ws.RegisterRoutes(mux)
	server := newTestServer(t, mux)
	waitIdle := func() {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for {
			ws.positionMutex.Lock()
			idle := !ws.positionBroadcastRunning && len(ws.positionClients) == 0
			ws.positionMutex.Unlock()
			if idle {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("position broadcast did not stop after the last client left")
			}
			time.Sleep(time.Millisecond)
		}
	}
	waitIdle()
	for range 2 {
		client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws/updatePosForClients", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { client.Close() })
		client.SetReadDeadline(time.Now().Add(time.Second))
		var units []model.UnitData
		if err := client.ReadJSON(&units); err != nil {
			t.Fatalf("connected client received no broadcast: %v", err)
		}
		client.Close()
		waitIdle()
	}
}

func TestStalledBoardClientIsDisconnected(t *testing.T) {
	ws := NewWebSocketHandler(model.NewState())
	mux := http.NewServeMux()
	ws.RegisterRoutes(mux)
	server := newTestServer(t, mux)
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws/updateUnitsForClients", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	readRulerSession(t, client)
	ws.boardMutex.Lock()
	for conn := range ws.boardClients {
		if err := conn.UnderlyingConn().(*net.TCPConn).SetWriteBuffer(1024); err != nil {
			t.Fatal(err)
		}
	}
	ws.boardMutex.Unlock()
	// Stop reading and fill the socket buffer. The write must release the board lock.
	done := make(chan struct{})
	go func() { ws.broadcastUnits([]byte(strings.Repeat("x", 8<<20))); close(done) }()
	select {
	case <-done:
	case <-time.After(socketWriteTimeout + 3*time.Second):
		t.Fatal("stalled client blocked the board")
	}
	deadline := time.Now().Add(socketWriteTimeout + time.Second)
	for {
		ws.boardMutex.Lock()
		remaining := len(ws.boardClients)
		ws.boardMutex.Unlock()
		if remaining == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("stalled client was retained")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestSlowClientDoesNotDelayOtherPlayers(t *testing.T) {
	ws := NewWebSocketHandler(model.NewState())
	mux := http.NewServeMux()
	ws.RegisterRoutes(mux)
	server := newTestServer(t, mux)
	connect := func() *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws/updateUnitsForClients", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		readRulerSession(t, conn)
		return conn
	}
	slow := connect()
	healthy := connect()
	ws.boardMutex.Lock()
	for conn := range ws.boardClients {
		if err := conn.UnderlyingConn().(*net.TCPConn).SetWriteBuffer(1024); err != nil {
			t.Fatal(err)
		}
	}
	ws.boardMutex.Unlock()
	// A blocked write is much longer than a frame, but must not hold the board lock.
	received := make(chan error, 1)
	go func() {
		healthy.SetReadDeadline(time.Now().Add(time.Second))
		_, _, err := healthy.ReadMessage()
		if err == nil {
			_, message, readErr := healthy.ReadMessage()
			err = readErr
			if err == nil && string(message) != "next drawing batch" {
				err = fmt.Errorf("messages arrived out of order")
			}
		}
		received <- err
	}()
	_ = slow // Deliberately leave this connection unread.
	start := time.Now()
	ws.broadcastUnits([]byte(strings.Repeat("x", 1<<20)))
	ws.broadcastUnits([]byte("next drawing batch"))
	if time.Since(start) > 100*time.Millisecond {
		t.Fatal("network write blocked board producers")
	}
	select {
	case err := <-received:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("slow player delayed a healthy player's drawing")
	}
}

func assertOriginHandshake(t *testing.T, endpoint string, headers http.Header, status int) {
	t.Helper()
	conn, response, err := websocket.DefaultDialer.Dial(endpoint, headers)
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

func TestStrictWebSocketOrigins(t *testing.T) {
	policy, err := NewOriginPolicy("https://board.example", false)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := NewWebSocketHandlerWithOriginPolicy(model.NewState(), policy)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	ws.RegisterRoutes(mux)
	server := newTestServer(t, mux)
	t.Cleanup(ws.Close)
	for _, path := range []string{"/ws/updateServer", "/ws/updatePosForClients", "/ws/updateUnitsForClients"} {
		t.Run(path, func(t *testing.T) {
			endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + path
			for _, test := range []struct {
				name    string
				headers http.Header
				status  int
			}{
				{"absent", nil, 101},
				{"approved over HTTP backend", http.Header{"Origin": {"https://board.example"}}, 101},
				{"case default port", http.Header{"Origin": {"HTTPS://BOARD.EXAMPLE:443"}}, 101},
				{"foreign", http.Header{"Origin": {"https://foreign.example"}}, 403},
				{"HTTP", http.Header{"Origin": {"http://board.example"}}, 403},
				{"wrong port", http.Header{"Origin": {"https://board.example:8443"}}, 403},
				{"empty", http.Header{"Origin": {""}}, 403},
				{"null", http.Header{"Origin": {"null"}}, 403},
				{"malformed", http.Header{"Origin": {"https://%"}}, 403},
				{"repeated", http.Header{"Origin": {"https://board.example", "https://board.example"}}, 403},
				{"comma list", http.Header{"Origin": {"https://board.example,https://board.example"}}, 403},
				{"userinfo", http.Header{"Origin": {"https://user@board.example"}}, 403},
				{"path", http.Header{"Origin": {"https://board.example/"}}, 403},
				{"query", http.Header{"Origin": {"https://board.example?"}}, 403},
				{"fragment", http.Header{"Origin": {"https://board.example#"}}, 403},
				{"forwarded spoof", http.Header{"Origin": {"https://foreign.example"}, "X-Forwarded-Host": {"board.example"}, "X-Forwarded-Proto": {"https"}}, 403},
			} {
				t.Run(test.name, func(t *testing.T) {
					assertOriginHandshake(t, endpoint, test.headers, test.status)
				})
			}
		})
	}
}

func TestStrictWebSocketOriginRejectionRecovery(t *testing.T) {
	for _, path := range []string{"/ws/updateServer", "/ws/updatePosForClients", "/ws/updateUnitsForClients"} {
		t.Run(path, func(t *testing.T) {
			policy, err := NewOriginPolicy("https://board.example", false)
			if err != nil {
				t.Fatal(err)
			}
			ws, err := NewWebSocketHandlerWithOriginPolicy(model.NewState(), policy)
			if err != nil {
				t.Fatal(err)
			}
			mux := http.NewServeMux()
			ws.RegisterRoutes(mux)
			server := newTestServer(t, mux)
			t.Cleanup(ws.Close)
			endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + path
			for range cap(ws.socketSlots) + 1 {
				assertOriginHandshake(t, endpoint, http.Header{"Origin": {"https://foreign.example"}}, 403)
			}
			assertOriginHandshake(t, endpoint, http.Header{"Origin": {"https://board.example"}}, 101)
		})
	}
}

func TestDevelopmentWebSocketOrigins(t *testing.T) {
	policy, err := NewOriginPolicy("ignored", true)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := NewWebSocketHandlerWithOriginPolicy(model.NewState(), policy)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	ws.RegisterRoutes(mux)
	server := newTestServer(t, mux)
	t.Cleanup(ws.Close)
	for _, path := range []string{"/ws/updateServer", "/ws/updatePosForClients", "/ws/updateUnitsForClients"} {
		t.Run(path, func(t *testing.T) {
			endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + path
			assertOriginHandshake(t, endpoint, nil, 101)
			assertOriginHandshake(t, endpoint, http.Header{"Origin": {server.URL}}, 101)
			assertOriginHandshake(t, endpoint, http.Header{"Origin": {"https" + strings.TrimPrefix(server.URL, "http")}}, 101)
			assertOriginHandshake(t, endpoint, http.Header{"Origin": {"http://foreign.example"}}, 403)
			assertOriginHandshake(t, endpoint, http.Header{"Origin": {server.URL + "/"}}, 403)
		})
	}
}

func TestWebSocketOrigins(t *testing.T) {
	ws := NewWebSocketHandler(model.NewState())
	mux := http.NewServeMux()
	ws.RegisterRoutes(mux)
	server := newTestServer(t, mux)
	for _, path := range []string{"/ws/updateServer", "/ws/updatePosForClients", "/ws/updateUnitsForClients"} {
		for _, origin := range []string{"", server.URL, "https://other.example"} {
			t.Run(path+"/"+origin, func(t *testing.T) {
				headers := http.Header{}
				if origin != "" {
					headers.Set("Origin", origin)
				}
				conn, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+path, headers)
				if origin == "https://other.example" {
					if conn != nil {
						conn.Close()
						t.Fatal("foreign origin was accepted")
					}
					if err == nil || response == nil || response.StatusCode != http.StatusForbidden {
						t.Fatalf("foreign origin: %v, %v", response, err)
					}
					response.Body.Close()
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				conn.Close()
			})
		}
	}
}
