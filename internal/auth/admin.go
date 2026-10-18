package auth

import (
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
	Admit(string, string) error
	CreateInvitation(string) (string, error)
	Invitations(string) []persistence.Invitation
	RevokeInvitation(string, string) error
}

var adminTemplate = template.Must(template.ParseFS(templates.FS, "admin.html"))

func (m *Manager) admin(w http.ResponseWriter, r *http.Request) {
	user := CurrentUser(r)
	if m.config.Access == nil || user == nil || !m.config.Access.IsAdmin(user.ID) {
		http.Error(w, "Only server administrators can manage invitations.", http.StatusForbidden)
		return
	}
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
		if err != nil {
			message = "Could not update invitations. Check server storage or the pending invitation limit."
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	adminTemplate.Execute(w, struct {
		Link, Error string
		Invites     []persistence.Invitation
	}{link, message, m.config.Access.Invitations(user.ID)})
}
