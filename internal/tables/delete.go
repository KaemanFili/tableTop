package tables

import (
	"context"
	"errors"
	"html/template"
	"log"
	"net/http"
	"time"

	"tableTop/main/internal/app/persistence"
	"tableTop/main/internal/auth"
	"tableTop/main/templates"
)

var deleteTemplate = template.Must(template.ParseFS(templates.FS, "delete-tabletop.html"))

func (m *Manager) confirmDelete(w http.ResponseWriter, r *http.Request) {
	table, exists := m.library.ByID(r.PathValue("table"))
	if !exists {
		http.NotFound(w, r)
		return
	}
	if user := auth.CurrentUser(r); table.OwnerID != user.ID && !user.IsAdmin {
		http.Error(w, persistence.ErrTableNotOwner.Error(), http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := deleteTemplate.Execute(w, table); err != nil {
		log.Println("Render tabletop deletion:", err)
	}
}

func (m *Manager) delete(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil || r.PostForm.Get("confirm") != "delete" {
		http.Error(w, "Confirm tabletop deletion before continuing.", http.StatusBadRequest)
		return
	}
	m.deleteMu.Lock()
	defer m.deleteMu.Unlock()
	id := r.PathValue("table")
	table, exists := m.library.ByID(id)
	if !exists {
		http.NotFound(w, r)
		return
	}
	user := auth.CurrentUser(r)
	if table.OwnerID != user.ID && !user.IsAdmin {
		http.Error(w, persistence.ErrTableNotOwner.Error(), http.StatusForbidden)
		return
	}
	owner := table.OwnerID
	if err := m.library.BeginDelete(id, owner); err != nil {
		switch {
		case errors.Is(err, persistence.ErrTableNotFound):
			http.NotFound(w, r)
		case errors.Is(err, persistence.ErrTableNotOwner):
			http.Error(w, err.Error(), http.StatusForbidden)
		default:
			log.Println("Begin tabletop deletion:", err)
			m.renderLobby(w, r, "Could not start deletion. Please try again.", http.StatusInternalServerError)
		}
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	m.mu.Lock()
	board := m.boards[id]
	m.mu.Unlock()
	var err error
	if board != nil {
		err = board.stop(ctx)
	}
	if err == nil && m.store != nil {
		err = m.store.DeleteScope(id)
	}
	if err == nil {
		err = persistence.RemoveTableFiles(m.dir, id, m.limits)
	}
	if err == nil {
		err = m.library.FinishDelete(id, owner)
	}
	if err != nil {
		log.Println("Delete tabletop:", err)
		m.renderLobby(w, r, "Deletion is pending. Retry Delete tabletop to finish removing its data.", http.StatusInternalServerError)
		return
	}
	m.mu.Lock()
	delete(m.boards, id)
	m.mu.Unlock()
	http.Redirect(w, r, "/lobby", http.StatusSeeOther)
}
