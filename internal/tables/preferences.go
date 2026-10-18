package tables

import (
	"errors"
	"html/template"
	"log"
	"net/http"

	"tableTop/main/internal/app/model"
	"tableTop/main/internal/app/persistence"
	"tableTop/main/internal/auth"
	"tableTop/main/templates"
)

var preferencesTemplate = template.Must(template.ParseFS(templates.FS, "preferences.html"))

func (m *Manager) showPreferences(w http.ResponseWriter, r *http.Request) {
	user := auth.CurrentUser(r)
	if user == nil {
		http.Error(w, "Sign in to view preferences.", http.StatusUnauthorized)
		return
	}
	preferences := m.preferences.ForUser(user.ID)
	action := r.URL.Query().Get("action")
	if !validHotkeyAction(action) {
		action = model.HotkeyActions()[0].ID
	}
	m.renderPreferences(w, r, preferences, preferenceEditor{action, model.HotkeyLabel(preferences.Hotkeys[action])}, "", http.StatusOK)
}

type preferenceEditor struct{ Action, Hotkey string }

func (m *Manager) renderPreferences(w http.ResponseWriter, r *http.Request, preferences model.PlayerPreferences, editor preferenceEditor, message string, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := preferencesTemplate.Execute(w, struct {
		User             *auth.User
		Hotkeys          []hotkeyPreferenceRow
		Editor           preferenceEditor
		PreferenceError  string
		PreferencesSaved bool
	}{auth.CurrentUser(r), hotkeyPreferenceRows(preferences), editor, message, r.URL.Query().Get("saved") == "1" && message == ""}); err != nil {
		log.Println("Render player preferences:", err)
	}
}

type hotkeyPreferenceRow struct {
	model.HotkeyAction
	Binding, Display string
}

func hotkeyPreferenceRows(preferences model.PlayerPreferences) []hotkeyPreferenceRow {
	var rows []hotkeyPreferenceRow
	for _, action := range model.HotkeyActions() {
		binding := preferences.Hotkeys[action.ID]
		rows = append(rows, hotkeyPreferenceRow{action, binding, model.HotkeyLabel(binding)})
	}
	return rows
}

func validHotkeyAction(id string) bool {
	for _, action := range model.HotkeyActions() {
		if action.ID == id {
			return true
		}
	}
	return false
}

func (m *Manager) savePreferences(w http.ResponseWriter, r *http.Request) {
	user := auth.CurrentUser(r)
	if user == nil {
		http.Error(w, "Sign in to save preferences.", http.StatusUnauthorized)
		return
	}
	preferences := m.preferences.ForUser(user.ID)
	editor := preferenceEditor{Action: model.HotkeyActions()[0].ID}
	fail := func(message string, status int) {
		m.renderPreferences(w, r, m.preferences.ForUser(user.ID), editor, message, status)
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		fail("The preferences form could not be read. Try again.", http.StatusBadRequest)
		return
	}
	editor = preferenceEditor{r.PostForm.Get("action"), r.PostForm.Get("hotkey")}
	allowed := map[string]bool{"action": true, "hotkey": true, "reset": true}
	for key, values := range r.PostForm {
		if !allowed[key] || len(values) != 1 {
			fail("The preferences form contains an unknown or repeated field.", http.StatusBadRequest)
			return
		}
	}
	if reset := r.PostForm.Get("reset"); reset != "" {
		if reset != "hotkeys" {
			fail("Choose Save hotkey or Clear all hotkeys.", http.StatusBadRequest)
			return
		}
		preferences.Hotkeys = nil
		editor = preferenceEditor{Action: model.HotkeyActions()[0].ID}
	} else {
		if !validHotkeyAction(editor.Action) {
			fail("Choose a utility to change its hotkey.", http.StatusBadRequest)
			return
		}
		binding, err := model.NormalizeHotkey(editor.Hotkey)
		if err != nil {
			fail(err.Error(), http.StatusBadRequest)
			return
		}
		if preferences.Hotkeys == nil {
			preferences.Hotkeys = make(map[string]string)
		}
		if binding == "" {
			delete(preferences.Hotkeys, editor.Action)
		} else {
			preferences.Hotkeys[editor.Action] = binding
		}
	}
	if err := preferences.Validate(); err != nil {
		fail(err.Error(), http.StatusBadRequest)
		return
	}
	var saveErr error
	if r.PostForm.Get("reset") == "hotkeys" {
		saveErr = m.preferences.Save(user.ID, preferences)
	} else {
		saveErr = m.preferences.SetHotkey(user.ID, editor.Action, preferences.Hotkeys[editor.Action])
	}
	if err := saveErr; err != nil {
		if errors.Is(err, persistence.ErrPreferenceValidation) {
			fail("That hotkey is already assigned to another utility.", http.StatusBadRequest)
			return
		}
		log.Println("Save player preferences:", err)
		message, status := "Your preferences could not be saved. Try again.", http.StatusInternalServerError
		if errors.Is(err, persistence.ErrStorageLimit) {
			message, status = "Your preferences could not be saved because server storage is full.", http.StatusInsufficientStorage
		}
		fail(message, status)
		return
	}
	http.Redirect(w, r, "/preferences?saved=1&action="+editor.Action, http.StatusSeeOther)
}
