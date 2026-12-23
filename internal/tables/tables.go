package tables

import (
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"tableTop/main/internal/app/model"
	"tableTop/main/internal/app/persistence"
	"tableTop/main/internal/auth"
	"tableTop/main/internal/handlers"
	"tableTop/main/internal/plugins"
	"tableTop/main/templates"
)

type Manager struct {
	// Optional invite-only seat reclamation policy, set before serving.
	RetiredBrowser func(string) bool
	library        *persistence.TableLibrary
	preferences    *persistence.PlayerPreferencesLibrary
	dir, assets    string
	mu             sync.Mutex
	boards         map[string]*managedBoard
	deleteMu       sync.Mutex
	limits         *persistence.StorageLimits
	store          persistence.LibraryStore
	pluginDirs     []string
	pluginBounds   plugins.Bounds
	originPolicy   handlers.OriginPolicy
}

func New(dir, assets string, limits ...*persistence.StorageLimits) (*Manager, error) {
	return NewWithStore(dir, assets, nil, limits...)
}

func NewWithStore(dir, assets string, store persistence.LibraryStore, limits ...*persistence.StorageLimits) (*Manager, error) {
	var storage *persistence.StorageLimits
	if len(limits) > 0 {
		storage = limits[0]
	}
	library, err := persistence.NewTableLibrary(dir, storage)
	if err != nil {
		return nil, err
	}
	preferences, err := persistence.NewPlayerPreferencesLibrary(dir, storage)
	if err != nil {
		return nil, err
	}
	bounds, err := plugins.BoundsFromEnvironment()
	if err != nil {
		return nil, err
	}
	manager := &Manager{library: library, preferences: preferences, dir: dir, assets: assets, boards: make(map[string]*managedBoard), limits: storage, store: store, pluginDirs: plugins.Directories(assets), pluginBounds: bounds}
	return manager, nil
}

// NewWithStoreAndOriginPolicy requires an explicit policy for every lazily created
// board. Application startup uses this constructor; New and NewWithStore retain
// the compatibility socket behavior. A nil policy returns an error.
func NewWithStoreAndOriginPolicy(dir, assets string, store persistence.LibraryStore, policy handlers.OriginPolicy, limits ...*persistence.StorageLimits) (*Manager, error) {
	if policy == nil {
		return nil, errors.New("WebSocket origin policy is required")
	}
	manager, err := NewWithStore(dir, assets, store, limits...)
	if err != nil {
		return nil, err
	}
	manager.originPolicy = policy
	return manager, nil
}

// WarmPlugins validates installed versions for the lobby and pinned sessions.
// Later discovery reuses the validated packs and still detects file changes.
func (m *Manager) WarmPlugins() int {
	return len(plugins.Discover(m.pluginDirs, m.pluginBounds))
}

func (m *Manager) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /lobby", m.lobby)
	mux.HandleFunc("GET /preferences", m.showPreferences)
	mux.HandleFunc("POST /preferences", m.savePreferences)
	mux.HandleFunc("POST /sessions", m.create)
	mux.HandleFunc("POST /sessions/join", m.join)
	mux.HandleFunc("POST /sessions/{table}/initialize", m.retryInitialization)
	mux.HandleFunc("GET /sessions/{table}/delete", m.confirmDelete)
	mux.HandleFunc("POST /sessions/{table}/delete", m.delete)
	mux.HandleFunc("/sessions/{table}/{path...}", m.board)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/lobby", http.StatusSeeOther)
	})
}

type tablePermissions struct {
	GM, CanDelete bool
}

// A native invite grants player access only, even if a stored owner ID matches.
func permissionsFor(user *auth.User, table persistence.TableDefinition) tablePermissions {
	if user.InvitedPlayer {
		return tablePermissions{}
	}
	owner := table.OwnerID == user.ID
	return tablePermissions{GM: owner, CanDelete: owner || user.IsAdmin}
}

var lobbyTemplate = template.Must(template.New("lobby.html").Funcs(template.FuncMap{
	"permissionsFor": permissionsFor,
}).ParseFS(templates.FS, "lobby.html"))

// New tables use the latest available version. Existing bindings still resolve
// against every installed version, even when a newer pack has a different name.
func (m *Manager) pluginChoices() []plugins.Pack {
	packs := plugins.Discover(m.pluginDirs, m.pluginBounds)
	latest := make(map[string]int)
	for _, pack := range packs {
		latest[pack.ID] = max(latest[pack.ID], pack.Version)
	}
	return slices.DeleteFunc(packs, func(pack plugins.Pack) bool {
		return pack.Version < latest[pack.ID]
	})
}

func (m *Manager) renderLobby(w http.ResponseWriter, r *http.Request, message string, status int) {
	user := auth.CurrentUser(r)
	tables := m.library.ForUser(user.ID)
	if user.IsAdmin {
		tables = m.library.All()
	}
	var choices []plugins.Pack
	if !user.InvitedPlayer {
		choices = m.pluginChoices()
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	lobbyTemplate.Execute(w, struct {
		User          *auth.User
		Tables        []persistence.TableDefinition
		Plugins       []plugins.Pack
		Error, Invite string
	}{user, tables, choices, message, r.URL.Query().Get("invite")})
}

func (m *Manager) lobby(w http.ResponseWriter, r *http.Request) {
	m.renderLobby(w, r, "", http.StatusOK)
}

func (m *Manager) create(w http.ResponseWriter, r *http.Request) {
	user := auth.CurrentUser(r)
	if user.InvitedPlayer {
		http.Error(w, "Only the GM can create sessions.", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		m.renderLobby(w, r, "Enter a session name.", http.StatusBadRequest)
		return
	}
	m.deleteMu.Lock()
	defer m.deleteMu.Unlock()
	var selected *plugins.Pack
	for _, pack := range m.pluginChoices() {
		if pack.Selection() == r.PostForm.Get("plugin") {
			copy := pack
			selected = &copy
			break
		}
	}
	if selected == nil {
		m.renderLobby(w, r, "Choose an available plugin.", http.StatusBadRequest)
		return
	}
	table, err := m.library.CreateBound(r.Form.Get("name"), user.ID, selected.Binding())
	if err != nil {
		if errors.Is(err, model.ErrCapacity) {
			m.renderLobby(w, r, err.Error(), http.StatusConflict)
			return
		}
		if errors.Is(err, persistence.ErrStorageLimit) {
			m.renderLobby(w, r, err.Error(), http.StatusInsufficientStorage)
			return
		}
		m.renderLobby(w, r, "Could not create the session. Use a name between 1 and 80 characters.", http.StatusBadRequest)
		return
	}
	if err := m.initialize(table.ID); err != nil {
		log.Println("Initialize tabletop:", err)
		m.renderLobby(w, r, "Initialization is pending. Retry initialization to finish creating this tabletop.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/sessions/"+table.ID+"/", http.StatusSeeOther)
}

func (m *Manager) join(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		m.renderLobby(w, r, "Enter a join code.", http.StatusBadRequest)
		return
	}
	table, err := m.library.JoinWithReclamation(strings.TrimSpace(r.Form.Get("code")), auth.CurrentUser(r).ID, m.RetiredBrowser)
	if err != nil {
		if errors.Is(err, model.ErrCapacity) {
			m.renderLobby(w, r, err.Error(), http.StatusConflict)
			return
		}
		if errors.Is(err, persistence.ErrStorageLimit) {
			m.renderLobby(w, r, err.Error(), http.StatusInsufficientStorage)
			return
		}
		m.renderLobby(w, r, "Could not join that session. Check the join code and try again.", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/sessions/"+table.ID+"/", http.StatusSeeOther)
}

func (m *Manager) board(w http.ResponseWriter, r *http.Request) {
	table, exists := m.library.ByID(r.PathValue("table"))
	if !exists || table.Deleting || table.Initialization != "" {
		http.NotFound(w, r)
		return
	}
	user := auth.CurrentUser(r)
	if !table.HasMember(user.ID) {
		if r.Method == "GET" && r.PathValue("path") == "" {
			http.Redirect(w, r, "/lobby?invite="+url.QueryEscape(table.ID), http.StatusSeeOther)
		} else {
			http.Error(w, "Join this session before accessing its board.", http.StatusForbidden)
		}
		return
	}
	handler, err := m.handler(table.ID)
	if err != nil {
		if errors.Is(err, persistence.ErrTableNotFound) {
			http.NotFound(w, r)
			return
		}
		log.Println("Load tabletop:", err)
		http.Error(w, "Could not load this session.", http.StatusInternalServerError)
		return
	}
	request := auth.WithTableRole(r, permissionsFor(user, table).GM)
	request.URL = new(url.URL)
	*request.URL = *r.URL
	request.URL.Path = "/" + r.PathValue("path")
	request.URL.RawPath = ""
	handler.ServeHTTP(w, request)
}

func (m *Manager) handler(id string) (http.Handler, error) {
	m.mu.Lock()
	table, exists := m.library.ByID(id)
	if !exists || table.Deleting || table.Initialization != "" {
		m.mu.Unlock()
		return nil, persistence.ErrTableNotFound
	}
	if handler := m.boards[id]; handler != nil {
		m.mu.Unlock()
		validate := handler.defaults.Validate
		if metadata, ok := handler.defaults.(interface{ ValidateMetadata() error }); ok {
			validate = metadata.ValidateMetadata
		}
		if err := validate(); err != nil {
			return nil, err
		}
		return handler, nil
	}
	defer m.mu.Unlock()
	if table.PluginBinding == nil {
		return nil, errors.New("tabletop has no plugin binding; create a new tabletop")
	}
	defaults, err := plugins.Resolve(m.pluginDirs, m.pluginBounds, *table.PluginBinding)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(m.dir, "sessions", id)
	var unitStore persistence.DocumentStore[model.UnitDefinition]
	var mapStore persistence.DocumentStore[model.MapDefinition]
	if m.store != nil {
		unitStore = m.store.Units(id)
		mapStore = m.store.Maps(id)
	}
	units, err := persistence.NewUnitLibraryWithStore(dir, unitStore, m.limits)
	if err != nil {
		return nil, err
	}
	maps, err := persistence.NewMapLibraryWithStore(dir, mapStore, m.limits)
	if err != nil {
		return nil, err
	}
	units.SetDefaults(defaults)
	maps.SetDefaults(defaults)
	statuses, err := persistence.EffectiveStatuses(dir, id, m.store, m.limits, defaults)
	if err != nil {
		return nil, err
	}
	state, err := model.NewStateWithStatuses(statuses)
	if err != nil {
		return nil, err
	}
	var sockets *handlers.WebSocketHandler
	if m.originPolicy == nil {
		sockets = handlers.NewWebSocketHandler(state)
	} else {
		sockets, err = handlers.NewWebSocketHandlerWithOriginPolicy(state, m.originPolicy)
		if err != nil {
			return nil, err
		}
	}
	endpoints := handlers.NewTableEndpointHandler(state, sockets, units, maps, m.assets, "/sessions/"+id, m.preferences, defaults.DicePresets())
	mux := http.NewServeMux()
	endpoints.RegisterRoutes(mux)
	sockets.RegisterRoutes(mux)
	sockets.StartPositionBroadcast()
	board := &managedBoard{handler: mux, sockets: sockets, defaults: defaults}
	m.boards[id] = board
	return board, nil
}
