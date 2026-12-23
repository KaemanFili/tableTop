package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"tableTop/main/internal/app/model"
	"tableTop/main/internal/app/persistence"
	"tableTop/main/internal/auth"
	"tableTop/main/internal/handlers"
	"tableTop/main/internal/plugins"
	"tableTop/main/internal/tables"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dev := flag.Bool("dev", false, "force the unauthenticated development board, ignoring authentication settings")
	inviteContainer := flag.Bool("invite-container", false, "listen inside the invite-only container with host loopback port publishing")
	flag.Parse()
	private, addr := startupMode(*dev)
	if *inviteContainer {
		if private || os.Getenv("TABLETOP_AUTH_PROVIDER") != "invite" {
			return fmt.Errorf("-invite-container requires invite-only mode")
		}
		addr = ":18080"
	}
	originPolicy, err := configureSocketOriginPolicy(private)
	if err != nil {
		return fmt.Errorf("configure WebSocket origins: %w", err)
	}
	limits, err := persistence.StorageLimitsFromEnvironment("data")
	if err != nil {
		return fmt.Errorf("configure storage limits: %w", err)
	}
	authentication, err := configureAuthentication(private, "data", limits)
	if err != nil {
		return fmt.Errorf("configure server access: %w", err)
	}

	mongoStore, err := connectMongoStore()
	if err != nil {
		return err
	}
	var store persistence.LibraryStore
	if mongoStore != nil {
		defer mongoStore.Close(context.Background())
		store = mongoStore
	}
	mux := http.NewServeMux()
	mux.Handle("/static/", handlers.StaticAssets(http.Dir("static")))
	var handler http.Handler = mux
	if authentication != nil {
		if err := registerAuthenticatedRoutes(mux, authentication, store, limits, originPolicy); err != nil {
			return err
		}
		handler = authentication.Middleware(mux)
	} else if err := registerDevelopmentRoutes(mux, store, limits, originPolicy); err != nil {
		return err
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           handlers.Guard(handler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	return server.ListenAndServe()
}

// Only an unconfigured host defaults to the private board. Even partial or
// legacy auth settings must go through validation, never bypass sign-in.
func startupMode(forceDev bool) (private bool, addr string) {
	if forceDev {
		// Compose publishes this container listener on host loopback only.
		return true, ":18080"
	}
	if os.Getenv("TABLETOP_AUTH_PROVIDER") == "invite" {
		return false, "127.0.0.1:18080"
	}
	for _, key := range []string{
		"TABLETOP_GM_PASSWORD", "TABLETOP_GM_PASSWORD_FILE",
		"TABLETOP_AUTH_PROVIDER", "TABLETOP_ADMIN_USER_IDS", "TABLETOP_WEBSOCKET_ALLOWED_ORIGINS",
		"AUTH_CLIENT_ID", "AUTH_CLIENT_SECRET", "AUTH_CLIENT_SECRET_FILE", "AUTH_REDIRECT_URL",
		"OIDC_ISSUER_URL", "OIDC_DISPLAY_NAME", "OIDC_ALLOW_HTTP",
		"OAUTH2_CLIENT_ID", "OAUTH2_CLIENT_SECRET", "OAUTH2_CLIENT_SECRET_FILE", "OAUTH2_REDIRECT_URL",
	} {
		if _, configured := os.LookupEnv(key); configured {
			return false, ":18080"
		}
	}
	return true, "127.0.0.1:18080"
}

func connectMongoStore() (*persistence.MongoStore, error) {
	uri := os.Getenv("TABLETOP_MONGODB_URI")
	if uri == "" {
		return nil, nil
	}
	database := os.Getenv("TABLETOP_MONGODB_DATABASE")
	if database == "" {
		database = "tabletop"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store, err := persistence.NewMongoStore(ctx, uri, database)
	if err != nil {
		return nil, fmt.Errorf("connect MongoDB: %w", err)
	}
	return store, nil
}

func configureSocketOriginPolicy(dev bool) (handlers.OriginPolicy, error) {
	if dev {
		return handlers.NewOriginPolicy("", true)
	}
	origins := os.Getenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS")
	if os.Getenv("TABLETOP_AUTH_PROVIDER") == "invite" {
		return handlers.NewInviteOriginPolicy(origins)
	}
	return handlers.NewOriginPolicy(origins, false)
}

func registerAuthenticatedRoutes(mux *http.ServeMux, authentication *auth.Manager, store persistence.LibraryStore, limits *persistence.StorageLimits, originPolicy handlers.OriginPolicy) error {
	sessions, err := tables.NewWithStoreAndOriginPolicy("data", ".", store, originPolicy, limits)
	if err != nil {
		return fmt.Errorf("load tabletop sessions: %w", err)
	}
	log.Print("Validating installed plugins before serving requests")
	started := time.Now()
	count := sessions.WarmPlugins()
	log.Printf("Plugin validation complete: %d available in %s", count, time.Since(started).Round(time.Millisecond))
	sessions.RetiredBrowser = authentication.RetiredBrowser
	sessions.RegisterRoutes(mux)
	authentication.RegisterRoutes(mux)
	return nil
}

func registerDevelopmentRoutes(mux *http.ServeMux, store persistence.LibraryStore, limits *persistence.StorageLimits, originPolicy handlers.OriginPolicy) error {
	defaults, err := plugins.Development("data", ".", store, limits)
	if err != nil {
		return fmt.Errorf("initialize development content: %w", err)
	}
	var unitStore persistence.DocumentStore[model.UnitDefinition]
	var mapStore persistence.DocumentStore[model.MapDefinition]
	if store != nil {
		unitStore = store.Units("dev")
		mapStore = store.Maps("dev")
	}
	library, err := persistence.NewUnitLibraryWithStore("data", unitStore, limits)
	if err != nil {
		return fmt.Errorf("load unit library: %w", err)
	}
	maps, err := persistence.NewMapLibraryWithStore("data", mapStore, limits)
	if err != nil {
		return fmt.Errorf("load map library: %w", err)
	}
	library.SetDefaults(defaults)
	maps.SetDefaults(defaults)
	statuses, err := persistence.EffectiveStatuses("data", "dev", store, limits, defaults)
	if err != nil {
		return fmt.Errorf("load statuses: %w", err)
	}
	state, err := model.NewStateWithStatuses(statuses)
	if err != nil {
		return err
	}
	sockets, err := handlers.NewWebSocketHandlerWithOriginPolicy(state, originPolicy)
	if err != nil {
		return err
	}
	handlers.NewEndpointHandler(state, sockets, library, maps).RegisterRoutes(mux)
	sockets.RegisterRoutes(mux)
	sockets.StartPositionBroadcast()
	log.Print("Running the unauthenticated board. Anyone with access can select GM mode.")
	return nil
}

func configureAuthentication(dev bool, dir string, limits *persistence.StorageLimits) (*auth.Manager, error) {
	if dev {
		return nil, nil
	}
	admins := auth.AdministratorIDsFromEnvironment()
	access, err := persistence.NewAccessLibrary(dir, admins, limits)
	if err != nil {
		return nil, err
	}
	manager, err := auth.FromEnvironment(access)
	if err != nil {
		return nil, err
	}
	if manager == nil {
		return nil, fmt.Errorf("incomplete authentication configuration; check provider and OAuth settings")
	}
	return manager, nil
}
