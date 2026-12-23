package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/oauth2"
	"golang.org/x/time/rate"
)

type Config struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	HTTPClient   *http.Client
	Provider     Provider
	OIDC         *OIDCConfig
	Access       Access
}

type User struct {
	ID            string
	Name          string
	AvatarURL     string
	IsGM          bool
	IsAdmin       bool
	InvitedPlayer bool // Browser-only identity; never a tabletop owner or administrator.
}

type userKey struct{}

func CurrentUser(r *http.Request) *User {
	user, _ := r.Context().Value(userKey{}).(*User)
	return user
}

// WithTableRole assigns permissions from the selected tabletop's owner.
func WithTableRole(r *http.Request, isGM bool) *http.Request {
	user := *CurrentUser(r)
	user.IsGM = isGM
	return r.WithContext(context.WithValue(r.Context(), userKey{}, &user))
}

// Query-based GM mode remains available only without authentication configured.
func IsGM(r *http.Request) bool {
	if user := CurrentUser(r); user != nil {
		return user.IsGM
	}
	return r.URL.Query().Get("gm") == "true"
}

type Manager struct {
	config                  Config
	invite                  *inviteMode
	origin                  string
	secure                  bool
	client                  *http.Client
	oauth                   oauth2.Config
	provider                Provider
	loginPath, callbackPath string
	admissionMu             sync.Mutex // Serialize session creation and teardown with server-wide removal.
	mu                      sync.Mutex
	sessions                map[string]*session
	states                  map[string]loginAttempt
	loginLimiter            *rate.Limiter
	socketCount             int
}

func AdministratorIDsFromEnvironment() []string {
	if os.Getenv("TABLETOP_AUTH_PROVIDER") == "invite" {
		return []string{inviteGMID}
	}
	ids := strings.FieldsFunc(os.Getenv("TABLETOP_ADMIN_USER_IDS"), func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	if os.Getenv("TABLETOP_AUTH_PROVIDER") == "oidc" {
		issuer := os.Getenv("OIDC_ISSUER_URL")
		for i, subject := range ids {
			ids[i] = OIDCUserID(issuer, subject)
		}
	}
	return ids
}

func FromEnvironment(access ...Access) (*Manager, error) {
	if os.Getenv("TABLETOP_AUTH_PROVIDER") == "invite" {
		return inviteFromEnvironment(access)
	}
	if os.Getenv("TABLETOP_GM_PASSWORD") != "" || os.Getenv("TABLETOP_GM_PASSWORD_FILE") != "" {
		return nil, errors.New("GM password settings require TABLETOP_AUTH_PROVIDER=invite")
	}
	config := Config{ClientID: os.Getenv("AUTH_CLIENT_ID"), ClientSecret: os.Getenv("AUTH_CLIENT_SECRET"), RedirectURL: os.Getenv("AUTH_REDIRECT_URL")}
	issuer, label, allowHTTP := os.Getenv("OIDC_ISSUER_URL"), os.Getenv("OIDC_DISPLAY_NAME"), os.Getenv("OIDC_ALLOW_HTTP")
	if allowHTTP != "" && allowHTTP != "true" && allowHTTP != "false" {
		return nil, errors.New("OIDC_ALLOW_HTTP must be true or false")
	}
	switch os.Getenv("TABLETOP_AUTH_PROVIDER") {
	case "", "discord":
		if issuer != "" || label != "" || allowHTTP == "true" {
			return nil, errors.New("set TABLETOP_AUTH_PROVIDER=oidc to use OIDC settings")
		}
	case "oidc":
		if issuer == "" {
			return nil, errors.New("set OIDC_ISSUER_URL when TABLETOP_AUTH_PROVIDER is oidc")
		}
		config.OIDC = &OIDCConfig{IssuerURL: issuer, DisplayName: label, AllowHTTP: allowHTTP == "true"}
	default:
		return nil, errors.New("TABLETOP_AUTH_PROVIDER must be invite, discord or oidc")
	}
	if path := os.Getenv("AUTH_CLIENT_SECRET_FILE"); path != "" {
		if config.ClientSecret != "" {
			return nil, errors.New("set only one of AUTH_CLIENT_SECRET and AUTH_CLIENT_SECRET_FILE")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, errors.New("could not read AUTH_CLIENT_SECRET_FILE")
		}
		config.ClientSecret = strings.TrimSpace(string(data))
	}
	if len(access) > 0 {
		config.Access = access[0]
	}
	if config.OIDC == nil && config.ClientID == "" && config.ClientSecret == "" && config.RedirectURL == "" {
		return nil, nil
	}
	return New(config)
}

func providerHTTPClient(base *http.Client) *http.Client {
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if base != nil {
		client.Transport = base.Transport
	}
	return client
}

func New(config Config) (*Manager, error) {
	if strings.TrimSpace(config.ClientID) == "" || strings.TrimSpace(config.ClientSecret) == "" || config.RedirectURL == "" {
		return nil, errors.New("set AUTH_CLIENT_ID, AUTH_REDIRECT_URL, and either AUTH_CLIENT_SECRET_FILE or AUTH_CLIENT_SECRET")
	}
	redirect, err := url.Parse(config.RedirectURL)
	if err != nil || redirect.Hostname() == "" || redirect.User != nil || redirect.RawQuery != "" || redirect.ForceQuery || strings.Contains(config.RedirectURL, "#") || redirect.RawPath != "" || !callbackPathPattern.MatchString(redirect.Path) {
		return nil, errors.New("AUTH_REDIRECT_URL must be an absolute URL with a callback path under /auth/, such as /auth/callback")
	}
	if redirect.Port() != "" || strings.HasSuffix(redirect.Host, ":") {
		if port, err := strconv.ParseUint(redirect.Port(), 10, 16); err != nil || port == 0 {
			return nil, errors.New("AUTH_REDIRECT_URL contains an invalid port")
		}
	}
	loopback := redirect.Hostname() == "localhost" || redirect.Hostname() == "127.0.0.1" || redirect.Hostname() == "::1"
	if redirect.Scheme != "https" && !(redirect.Scheme == "http" && loopback) {
		return nil, errors.New("use HTTPS for AUTH_REDIRECT_URL, or HTTP on localhost for development")
	}
	client := config.HTTPClient
	provider := config.Provider
	if config.OIDC != nil {
		if provider != nil {
			return nil, errors.New("configure either Provider or OIDC, not both")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		provider, err = NewOIDCProvider(context.WithValue(ctx, oauth2.HTTPClient, client), *config.OIDC, config.ClientID)
		if err != nil {
			return nil, err
		}
	}
	if p, ok := provider.(*oidcProvider); ok {
		if p.clientID != config.ClientID {
			return nil, errors.New("OIDC client ID does not match provider")
		}
		client = p.client
	} else if client == nil {
		client = providerHTTPClient(nil)
	}
	if provider == nil {
		provider = NewDiscordProvider()
	}
	if provider.Name() == "" || !loginPathPattern.MatchString(provider.LoginPath()) || provider.LoginPath() == redirect.Path || provider.Endpoint().AuthURL == "" || provider.Endpoint().TokenURL == "" {
		return nil, errors.New("provider must define a name, /auth/.../login path, and OAuth endpoints")
	}
	return &Manager{config: config, origin: redirect.Scheme + "://" + redirect.Host, secure: redirect.Scheme == "https", client: client,
		oauth:    oauth2.Config{ClientID: config.ClientID, ClientSecret: config.ClientSecret, RedirectURL: config.RedirectURL, Endpoint: provider.Endpoint(), Scopes: provider.Scopes()},
		provider: provider, loginPath: provider.LoginPath(), callbackPath: redirect.Path,
		sessions: make(map[string]*session), states: make(map[string]loginAttempt), loginLimiter: rate.NewLimiter(2, 20)}, nil
}

var callbackPathPattern = regexp.MustCompile(`^/auth(?:/[A-Za-z0-9_-]+)*/callback$`)
var loginPathPattern = regexp.MustCompile(`^/auth(?:/[A-Za-z0-9_-]+)*/login$`)

func (m *Manager) RegisterRoutes(mux *http.ServeMux) {
	if m.invite != nil {
		mux.HandleFunc("GET /login", m.inviteLogin)
		mux.HandleFunc("POST /login", m.inviteLogin)
		mux.HandleFunc("GET /auth/forget", m.forgetBrowser)
		mux.HandleFunc("POST /auth/forget", m.forgetBrowser)
	} else {
		mux.HandleFunc("GET /login", m.loginPage)
		mux.HandleFunc("GET "+m.loginPath, m.login)
		mux.HandleFunc("GET "+m.callbackPath, m.callback)
	}
	mux.HandleFunc("POST /auth/logout", m.logout)
	mux.HandleFunc("GET /admin/invites", m.adminOnly(m.admin))
	mux.HandleFunc("POST /admin/invites", m.adminOnly(m.admin))
	mux.HandleFunc("POST /admin/invites/{invite}/revoke", m.adminOnly(m.admin))
	mux.HandleFunc("GET /admin/whitelist", m.adminOnly(m.whitelist))
	mux.HandleFunc("POST /admin/whitelist/remove", m.adminOnly(m.whitelist))
}

func (m *Manager) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		// Keep the Origin header on same-origin form posts while withholding
		// referrers from external destinations, including the OAuth provider.
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
			origin := r.Header.Get("Origin")
			if (origin != "" && origin != m.origin) || r.Header.Get("Sec-Fetch-Site") == "cross-site" ||
				(m.invite != nil && (origin == "" || len(r.Header.Values("Origin")) != 1)) {
				http.Error(w, "Request origin does not match this app.", http.StatusForbidden)
				return
			}
		}
		oauthRoute := m.invite == nil && (r.URL.Path == m.loginPath || r.URL.Path == m.callbackPath)
		if r.URL.Path == "/login" || oauthRoute || r.URL.Path == "/auth/logout" || strings.HasPrefix(r.URL.Path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		token, user := m.authenticate(r)
		if user == nil {
			if r.Method == "GET" && r.Header.Get("HX-Request") != "true" && !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
				http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			} else {
				w.Header().Set("HX-Redirect", "/login")
				http.Error(w, "Sign in to continue.", http.StatusUnauthorized)
			}
			return
		}
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			if !m.canOpenSocket(token) {
				http.Error(w, "Too many open connections. Close unused tabs.", http.StatusTooManyRequests)
				return
			}
			w = &socketWriter{ResponseWriter: w, manager: m, token: token}
		} else if !m.allowRequest(token, r) {
			w.Header().Set("Retry-After", "10")
			http.Error(w, "Too many requests. Try again shortly.", http.StatusTooManyRequests)
			return
		}
		if user.InvitedPlayer && r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") {
			m.setCookie(w, m.sessionCookieName(), token, browserCookieAge)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	})
}
