package auth

import (
	"errors"
	"html/template"
	"net/http"
	"net/url"

	"tableTop/main/internal/app/persistence"
	"tableTop/main/templates"
)

// Access separates server enrollment from each tabletop's membership.
type Access interface {
	Allowed(string) bool
	IsAdmin(string) bool
	AdmitMember(id, name, code string) error
	Member(id string) (persistence.AccessMember, bool)
	Members(admin string) []persistence.AccessMember
	RemoveMember(admin, id string) error
	CreateInvitation(string) (string, error)
	Invitations(string) []persistence.Invitation
	RevokeInvitation(string, string) error
}

var adminTemplate = template.Must(template.ParseFS(templates.FS, "admin.html"))

var whitelistTemplate = template.Must(template.ParseFS(templates.FS, "whitelist.html"))

func (m *Manager) adminOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := CurrentUser(r)
		if m.config.Access == nil || user == nil || !m.config.Access.IsAdmin(user.ID) {
			http.Error(w, "Only server administrators can manage server access.", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (m *Manager) whitelist(w http.ResponseWriter, r *http.Request) {
	admin := CurrentUser(r).ID
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil || r.PostForm.Get("confirm") != "remove" || len(r.PostForm["member"]) != 1 || r.PostForm.Get("member") == "" {
			http.Error(w, "Confirm which member to remove.", http.StatusBadRequest)
			return
		}
		if err := m.removeMember(admin, r.PostForm.Get("member")); err != nil {
			if errors.Is(err, persistence.ErrStorageLimit) {
				http.Error(w, "Access was not removed. Free server storage and try again.", http.StatusInsufficientStorage)
			} else {
				http.Error(w, "Could not remove this member. Check the whitelist and server storage.", http.StatusConflict)
			}
			return
		}
		http.Redirect(w, r, "/admin/whitelist", http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	whitelistTemplate.Execute(w, struct {
		Members    []persistence.AccessMember
		InviteOnly bool
	}{m.config.Access.Members(admin), m.invite != nil})
}

func (m *Manager) admin(w http.ResponseWriter, r *http.Request) {
	user := CurrentUser(r)
	var link, message string
	if r.Method == http.MethodPost {
		var err error
		if id := r.PathValue("invite"); id != "" {
			err = m.config.Access.RevokeInvitation(user.ID, id)
		} else {
			var code string
			code, err = m.config.Access.CreateInvitation(user.ID)
			if err == nil {
				link = m.origin + "/login?invite=" + url.QueryEscape(code)
			}
		}
		if errors.Is(err, persistence.ErrWhitelistFull) {
			message = "The whitelist is full. Remove an unused entry from Whitelist before inviting another player."
		} else if err != nil {
			message = "Could not update invitations. Check server storage or the pending invitation limit."
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	adminTemplate.Execute(w, struct {
		Link, Error   string
		Invites       []persistence.Invitation
		LifetimeHours int
	}{link, message, m.config.Access.Invitations(user.ID), int(persistence.InvitationLifetime.Hours())})
}
