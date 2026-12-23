package auth

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

type delayedCloseConn struct {
	net.Conn
	started, release, closed chan struct{}
}

func (c *delayedCloseConn) Close() error {
	close(c.started)
	<-c.release
	close(c.closed)
	return nil
}

type removalAccess struct{ Access }

func (removalAccess) RemoveMember(admin, id string) error { return nil }

func TestRemoveMemberWaitsForSessionTeardown(t *testing.T) {
	for _, cause := range []string{"logout", "expiry"} {
		t.Run(cause, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := &Manager{config: Config{Access: removalAccess{}}, sessions: make(map[string]*session)}
				login := httptest.NewRecorder()
				m.newSession(login, User{ID: "member"}, "")
				cookie := login.Result().Cookies()[0]
				conn := &delayedCloseConn{started: make(chan struct{}), release: make(chan struct{}), closed: make(chan struct{})}
				tracked := &sessionConn{Conn: conn, manager: m, token: cookie.Value}
				m.mu.Lock()
				m.sessions[cookie.Value].connections[tracked] = struct{}{}
				m.socketCount++
				m.mu.Unlock()

				if cause == "logout" {
					r := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
					r.AddCookie(cookie)
					go m.logout(httptest.NewRecorder(), r)
				} else {
					time.Sleep(sessionLifetime)
				}
				<-conn.started
				// Mutex waits aren't durably blocked for synctest.Wait. Probe
				// the lifecycle lock directly while Close is suspended.
				if m.admissionMu.TryLock() {
					m.admissionMu.Unlock()
					t.Error("member removal can enter during socket teardown")
				}
				started := make(chan struct{})
				go func() {
					close(started)
					if err := m.removeMember("admin", "member"); err != nil {
						t.Error(err)
					}
					select {
					case <-conn.closed:
					default:
						t.Error("member removal returned before socket closed")
					}
				}()
				<-started
				close(conn.release)
			})
		})
	}
}
