package auth

import (
	"bufio"
	"cmp"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const sessionCookie = "tabletop_session"
const sessionLifetime = 12 * time.Hour

type session struct {
	user                         User
	logoutHint                   string
	expires                      time.Time
	timer                        *time.Timer
	connections                  map[*sessionConn]struct{}
	requests, uploads, creations *rate.Limiter
}

func (m *Manager) sessionCookieName() string {
	if m.invite == nil {
		return sessionCookie
	}
	// Cookies are shared across ports. Use the configured browser port to
	// avoid overwrites, not to hide credentials from other same-host services.
	_, host, _ := strings.Cut(m.origin, "://")
	_, port, _ := net.SplitHostPort(host) // Validated origins omit default ports.
	if m.secure {
		return "__Host-tabletop_invite_" + cmp.Or(port, "443")
	}
	return "tabletop_invite_" + cmp.Or(port, "80")
}

func (m *Manager) setCookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, HttpOnly: true, Secure: m.secure, SameSite: http.SameSiteLaxMode})
}

// A concurrent removal must either see this new session or prevent admission.
func (m *Manager) admitAndStartSession(w http.ResponseWriter, r *http.Request, user User, invite, logoutHint string) (bool, error) {
	m.admissionMu.Lock()
	defer m.admissionMu.Unlock()
	if access := m.config.Access; access != nil {
		if err := access.AdmitMember(user.ID, user.Name, invite); err != nil {
			return false, err
		}
		user.IsAdmin = access.IsAdmin(user.ID)
	}
	if old, err := r.Cookie(m.sessionCookieName()); err == nil {
		m.removeSessionLocked(old.Value)
	}
	user.IsGM = false
	return m.newSession(w, user, logoutHint), nil
}

func (m *Manager) removeMember(admin, id string) error {
	m.admissionMu.Lock()
	defer m.admissionMu.Unlock()
	if err := m.config.Access.RemoveMember(admin, id); err != nil {
		return err
	}
	// End every login, including upgraded connections. Old cookies must not
	// become valid again if this account accepts a new invitation later.
	m.mu.Lock()
	var tokens []string
	for token, record := range m.sessions {
		if record.user.ID == id {
			tokens = append(tokens, token)
		}
	}
	m.mu.Unlock()
	for _, token := range tokens {
		m.removeSessionLocked(token)
	}
	return nil
}

func (m *Manager) newSession(w http.ResponseWriter, user User, logoutHint string) bool {
	token := rand.Text()
	m.mu.Lock()
	count := 0
	for _, existing := range m.sessions {
		if existing.user.ID == user.ID {
			count++
		}
	}
	if len(m.sessions) >= 512 || count >= 4 {
		m.mu.Unlock()
		return false
	}
	record := sessionRecord(user)
	record.logoutHint = logoutHint
	record.expires = time.Now().Add(sessionLifetime)
	m.sessions[token] = record
	record.timer = time.AfterFunc(sessionLifetime, func() { m.removeSession(token) })
	m.mu.Unlock()
	m.setCookie(w, m.sessionCookieName(), token, int(sessionLifetime.Seconds()))
	return true
}

func sessionRecord(user User) *session {
	return &session{user: user, connections: make(map[*sessionConn]struct{}),
		requests: rate.NewLimiter(20, 60), uploads: rate.NewLimiter(rate.Every(10*time.Second), 3),
		creations: rate.NewLimiter(rate.Every(10*time.Second), 3)}
}

func (s *session) active() bool {
	return s != nil && (s.user.InvitedPlayer || time.Now().Before(s.expires))
}

func (m *Manager) allowRequest(token string, r *http.Request) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	record := m.sessions[token]
	if record == nil || !record.requests.Allow() {
		return false
	}
	if r.Method == http.MethodPost && (strings.HasSuffix(r.URL.Path, "/unit-library") || strings.HasSuffix(r.URL.Path, "/map-library")) {
		return record.uploads.Allow()
	}
	if r.Method == http.MethodPost && (r.URL.Path == "/sessions" || r.URL.Path == "/admin/invites") {
		return record.creations.Allow()
	}
	return true
}

// Requires mu. Bound all sockets, including multiple logins for one user.
func (m *Manager) canOpenSocketLocked(token string) bool {
	record := m.sessions[token]
	if record == nil || m.socketCount >= 256 {
		return false
	}
	count := 0
	for _, existing := range m.sessions {
		if existing.user.ID == record.user.ID {
			count += len(existing.connections)
		}
	}
	return count < 24
}

func (m *Manager) canOpenSocket(token string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.canOpenSocketLocked(token)
}

func (m *Manager) authenticate(r *http.Request) (string, *User) {
	cookie, err := r.Cookie(m.sessionCookieName())
	if err != nil || cookie.Value == "" {
		return "", nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	record := m.sessions[cookie.Value]
	if record == nil && m.invite != nil {
		// One cached session per admitted browser, bounded by the whitelist.
		// Lookup and publication under mu keep this atomic with socket removal.
		if member, ok := m.config.Access.Member(browserID(cookie.Value)); ok {
			// Even an imported whitelist must not attribute a player's rolls to the GM.
			if reservedPlayerName(member.Name) {
				member.Name = "Player"
			}
			record = sessionRecord(User{ID: member.ID, Name: member.Name, InvitedPlayer: true})
			m.sessions[cookie.Value] = record
		}
	}
	if !record.active() {
		return "", nil
	}
	user := record.user
	if m.config.Access != nil && !m.config.Access.Allowed(user.ID) {
		return "", nil
	}
	return cookie.Value, &user
}

// Only the first revocation of a live session can use its OIDC logout hint.
func (m *Manager) removeSession(token string) string {
	m.admissionMu.Lock()
	defer m.admissionMu.Unlock()
	return m.removeSessionLocked(token)
}

// Requires admissionMu through socket close: once the token is deleted,
// removeMember can no longer find this session to finish its teardown.
func (m *Manager) removeSessionLocked(token string) string {
	m.mu.Lock()
	record := m.sessions[token]
	delete(m.sessions, token)
	var connections []*sessionConn
	if record != nil {
		for conn := range record.connections {
			connections = append(connections, conn)
		}
	}
	m.mu.Unlock()
	if record == nil {
		return ""
	}
	if record.timer != nil {
		record.timer.Stop()
	}
	for _, conn := range connections {
		conn.Close()
	}
	if time.Now().Before(record.expires) {
		return record.logoutHint
	}
	return ""
}

func (m *Manager) logout(w http.ResponseWriter, r *http.Request) {
	if m.invite != nil {
		if _, user := m.authenticate(r); user != nil && user.InvitedPlayer {
			http.Redirect(w, r, "/auth/forget", http.StatusSeeOther)
			return
		}
	}
	m.setCookie(w, m.sessionCookieName(), "", -1)
	if cookie, err := r.Cookie(m.sessionCookieName()); err == nil {
		hint := m.removeSession(cookie.Value)
		if p, ok := m.provider.(*oidcProvider); ok && p.logoutEndpoint != nil && hint != "" {
			p.logout(w, hint, m.origin+"/login")
			return
		}
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// Track upgraded connections so logout and expiry also revoke open sockets.
type socketWriter struct {
	http.ResponseWriter
	manager *Manager
	token   string
}

// Closing a socket releases its session reference, including failed upgrades.
type sessionConn struct {
	net.Conn
	manager *Manager
	token   string
	once    sync.Once
}

func (conn *sessionConn) Close() error {
	conn.once.Do(func() {
		conn.manager.mu.Lock()
		if record := conn.manager.sessions[conn.token]; record != nil {
			delete(record.connections, conn)
		}
		conn.manager.socketCount--
		conn.manager.mu.Unlock()
	})
	return conn.Conn.Close()
}

func (w *socketWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("websocket connections are unavailable")
	}
	conn, buffer, err := hijacker.Hijack()
	if err != nil {
		return nil, nil, err
	}
	tracked := &sessionConn{Conn: conn, manager: w.manager, token: w.token}
	w.manager.mu.Lock()
	record := w.manager.sessions[w.token]
	valid := record.active() && w.manager.canOpenSocketLocked(w.token)
	if valid {
		record.connections[tracked] = struct{}{}
		w.manager.socketCount++
	}
	w.manager.mu.Unlock()
	if !valid {
		conn.Close()
		return nil, nil, errors.New("session expired")
	}
	return tracked, buffer, nil
}
