package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"html/template"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/time/rate"

	"tableTop/main/internal/app/persistence"
	"tableTop/main/internal/boardorigin"
	"tableTop/main/templates"
)

const inviteGMID = persistence.BrowserIDPrefix + "gm"
const browserCookieAge = 400 * 24 * 60 * 60 // Renew on page visits; the whitelist has no expiry.

type inviteMode struct {
	password   [sha256.Size]byte
	gmAttempts *rate.Limiter
}

func inviteFromEnvironment(access []Access) (*Manager, error) {
	if len(access) != 1 || access[0] == nil || !access[0].IsAdmin(inviteGMID) {
		return nil, errors.New("invite mode requires a GM-managed whitelist")
	}
	for _, key := range []string{"TABLETOP_ADMIN_USER_IDS", "AUTH_CLIENT_ID", "AUTH_CLIENT_SECRET", "AUTH_CLIENT_SECRET_FILE", "AUTH_REDIRECT_URL", "OIDC_ISSUER_URL", "OIDC_DISPLAY_NAME", "OIDC_ALLOW_HTTP"} {
		if os.Getenv(key) != "" {
			return nil, errors.New("unset " + key + " in invite mode")
		}
	}
	origin, err := boardorigin.Invite(os.Getenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS"))
	if err != nil {
		return nil, err
	}
	password := os.Getenv("TABLETOP_GM_PASSWORD")
	if path := os.Getenv("TABLETOP_GM_PASSWORD_FILE"); path != "" {
		if password != "" {
			return nil, errors.New("set only one of TABLETOP_GM_PASSWORD and TABLETOP_GM_PASSWORD_FILE")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, errors.New("could not read TABLETOP_GM_PASSWORD_FILE")
		}
		password = strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	}
	if !utf8.ValidString(password) || utf8.RuneCountInString(strings.TrimSpace(password)) < 12 || len(password) > 1024 || strings.ContainsAny(password, "\r\n") {
		return nil, errors.New("set TABLETOP_GM_PASSWORD or TABLETOP_GM_PASSWORD_FILE to a single line of at least 12 characters and at most 1024 bytes")
	}
	// The operator supplies the secret on every start. No password verifier
	// belongs in access.json; compare fixed-length values only in memory.
	return &Manager{
		config: Config{Access: access[0]}, origin: origin, secure: strings.HasPrefix(origin, "https://"),
		invite:   &inviteMode{password: sha256.Sum256([]byte(password)), gmAttempts: rate.NewLimiter(rate.Every(5*time.Second), 5)},
		sessions: make(map[string]*session), loginLimiter: rate.NewLimiter(2, 20),
	}, nil
}

// A browser proves membership with a random bearer cookie, not a display name
// or the ID shown in the whitelist. A new invitation creates a new identity.
func browserID(token string) string {
	digest := sha256.Sum256([]byte(token))
	return persistence.BrowserIDPrefix + hex.EncodeToString(digest[:])
}

// RetiredBrowser identifies seats that cannot be used again: an invitation
// always creates a fresh browser ID. Provider accounts can be readmitted.
func (m *Manager) RetiredBrowser(id string) bool {
	return m.invite != nil && strings.HasPrefix(id, persistence.BrowserIDPrefix) && !m.config.Access.Allowed(id)
}

// The server labels its one password holder GM in presence and roll events.
// Ignore spacing and invisible formatting when comparing the reserved label.
func reservedPlayerName(name string) bool {
	label := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	return label == "" || strings.EqualFold(label, "GM")
}

var inviteTemplate = template.Must(template.ParseFS(templates.FS, "invite.html"))

type invitePage struct {
	Invite, Next, Error string
	Forget              bool
}

func (page invitePage) render(w http.ResponseWriter, status int, message string) {
	page.Error = message
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	inviteTemplate.Execute(w, page)
}

func (m *Manager) inviteLogin(w http.ResponseWriter, r *http.Request) {
	if _, user := m.authenticate(r); user != nil {
		http.Redirect(w, r, "/lobby", http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodPost {
		query := r.URL.Query()
		page := invitePage{Next: safeReturn(query.Get("next"))}
		if code := query.Get("invite"); len(code) <= 128 {
			page.Invite = code
		}
		page.render(w, http.StatusOK, "")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil || len(r.PostForm.Get("invite")) > 128 {
		http.Error(w, "Invalid sign-in form.", http.StatusBadRequest)
		return
	}
	page := invitePage{Invite: r.PostForm.Get("invite"), Next: safeReturn(r.PostForm.Get("next"))}
	if page.Invite == "" {
		if !m.invite.gmAttempts.Allow() {
			w.Header().Set("Retry-After", "5")
			page.render(w, http.StatusTooManyRequests, "Too many GM attempts. Try again shortly.")
			return
		}
		password := sha256.Sum256([]byte(r.PostForm.Get("password")))
		if subtle.ConstantTimeCompare(password[:], m.invite.password[:]) != 1 {
			page.render(w, http.StatusUnauthorized, "Incorrect GM password.")
			return
		}
		started, err := m.admitAndStartSession(w, r, User{ID: inviteGMID, Name: "GM"}, "", "")
		if err != nil || !started {
			page.render(w, http.StatusTooManyRequests, "Too many GM sessions. Sign out of another browser first.")
			return
		}
	} else {
		if !m.loginLimiter.Allow() {
			page.render(w, http.StatusTooManyRequests, "Too many invitations. Try again shortly.")
			return
		}
		name := strings.TrimSpace(r.PostForm.Get("name"))
		if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80 || strings.IndexFunc(name, unicode.IsControl) != -1 {
			page.render(w, http.StatusBadRequest, "Enter a display name between 1 and 80 characters.")
			return
		}
		if reservedPlayerName(name) {
			page.render(w, http.StatusBadRequest, "Choose a visible display name other than GM.")
			return
		}
		// Never accept a browser-supplied identity for a new member. Only a
		// successful atomic whitelist write can issue a remembered cookie.
		token := rand.Text()
		err := m.config.Access.AdmitMember(browserID(token), name, page.Invite)
		if err != nil {
			switch {
			case errors.Is(err, persistence.ErrInvitation):
				page.render(w, http.StatusForbidden, "This invitation cannot be used. Ask your GM for a new link.")
			case errors.Is(err, persistence.ErrWhitelistFull):
				page.render(w, http.StatusConflict, "The whitelist is full. Ask your GM to free a place, then use this same invitation before it expires.")
			case errors.Is(err, persistence.ErrStorageLimit):
				page.render(w, http.StatusInsufficientStorage, "Server storage is full. Ask your GM to free space and try this link again.")
			default:
				page.render(w, http.StatusInternalServerError, "Could not save your invitation. Try this link again later.")
			}
			return
		}
		m.setCookie(w, m.sessionCookieName(), token, browserCookieAge)
	}
	if page.Next == "" {
		page.Next = "/lobby"
	}
	http.Redirect(w, r, page.Next, http.StatusSeeOther)
}

func (m *Manager) forgetBrowser(w http.ResponseWriter, r *http.Request) {
	user := CurrentUser(r)
	if user == nil || !user.InvitedPlayer {
		http.Error(w, "Only an invited player can forget this browser.", http.StatusForbidden)
		return
	}
	page := invitePage{Forget: true}
	if r.Method != http.MethodPost {
		page.render(w, http.StatusOK, "")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := r.ParseForm(); err != nil || r.PostForm.Get("confirm") != "forget" {
		page.render(w, http.StatusBadRequest, "Confirm to forget this browser.")
		return
	}
	// A browser may surrender only its own credential, never a submitted ID.
	if err := m.removeMember(inviteGMID, user.ID); err != nil {
		page.render(w, http.StatusConflict, "Could not forget this browser. Ask your GM to remove it from the whitelist.")
		return
	}
	m.setCookie(w, m.sessionCookieName(), "", -1)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
