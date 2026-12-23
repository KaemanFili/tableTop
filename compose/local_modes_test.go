package compose_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Render only: never connect to a daemon, start services or read a user's .env.
func TestLocalComposeOptions(t *testing.T) {
	if err := exec.Command("docker", "compose", "version").Run(); err != nil {
		t.Skip("requires Docker Compose v2")
	}
	type service struct {
		Image       string
		Networks    map[string]any
		NetworkMode string                                `json:"network_mode"`
		DependsOn   map[string]struct{ Condition string } `json:"depends_on"`
		Healthcheck struct{ Test []string }
		Command     []string
		Environment map[string]string
		Ports       []struct {
			HostIP    string `json:"host_ip"`
			Published string
			Target    int
		}
		Volumes []struct {
			Source   string
			Target   string
			ReadOnly bool `json:"read_only"`
		}
		Secrets []struct{ Source, Target string }
	}
	render := func(file string, env ...string) *exec.Cmd {
		cmd := exec.Command("docker", "compose", "--env-file", os.DevNull, "-f", "../"+file, "config", "--format", "json")
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "TABLETOP_AUTH_PROVIDER=untrusted", "TABLETOP_MONGODB_URI=untrusted"}, env...)
		return cmd
	}
	const client, admin = "DISCORD_CLIENT_ID=123", "DISCORD_ADMIN_USER_IDS=456"
	const callback = "AUTH_REDIRECT_URL=https://board.example/auth/discord/callback"
	const publicOrigin = "TABLETOP_WEBSOCKET_ALLOWED_ORIGINS=https://board.example"
	required := []string{client, admin, callback, publicOrigin}
	for i := range required {
		env := append(slices.Clone(required[:i]), required[i+1:]...)
		if render("compose.discord.yaml", env...).Run() == nil {
			t.Fatalf("Discord configuration accepted missing %s", strings.SplitN(required[i], "=", 2)[0])
		}
	}
	t.Run("compose.yaml/proxy", func(t *testing.T) {
		passwordFile := filepath.Join(t.TempDir(), "fake-password")
		out, err := render("compose.yaml", publicOrigin, "TABLETOP_GM_PASSWORD_FILE="+passwordFile).Output()
		if err != nil {
			t.Fatal(err)
		}
		var config struct {
			Services map[string]service
			Secrets  map[string]struct{ File string }
		}
		if err := json.Unmarshal(out, &config); err != nil {
			t.Fatal(err)
		}
		app := config.Services["tabletop"]
		if app.Environment["TABLETOP_WEBSOCKET_ALLOWED_ORIGINS"] != "https://board.example" || len(app.Ports) != 1 || app.Ports[0].HostIP != "127.0.0.1" {
			t.Fatal("the public HTTPS origin must not expose the HTTP backend")
		}
		if config.Secrets["gm_password"].File != passwordFile || app.Environment["TABLETOP_GM_PASSWORD_FILE"] != "/run/secrets/gm_password" {
			t.Fatal("overriding the host password file must not change its container path")
		}
	})
	for _, tc := range []struct{ file, project, exposed, port, provider, override string }{
		{"compose.yaml", "tabletop-local-invite", "tabletop", "18080", "invite", ""},
		{"compose.dev.yaml", "tabletop-local-board", "tabletop", "18080", "", ""},
		{"compose.discord.yaml", "tabletop-local-discord", "tabletop", "18080", "discord", ""},
		{"compose.keycloak.yaml", "tabletop-local-keycloak", "proxy", "8443", "oidc", ""},
		{"compose.yaml", "tabletop-local-invite", "tabletop", "19080", "invite", "19080"},
		{"compose.dev.yaml", "tabletop-local-board", "tabletop", "19080", "", "19080"},
		{"compose.discord.yaml", "tabletop-local-discord", "tabletop", "19080", "discord", "19080"},
		{"compose.keycloak.yaml", "tabletop-local-keycloak", "proxy", "9443", "oidc", "9443"},
	} {
		t.Run(tc.file+"/"+tc.port, func(t *testing.T) {
			inputs := []string{client, admin, callback, "TABLETOP_PORT=" + tc.override}
			if tc.provider == "invite" {
				inputs = append(inputs, "TABLETOP_GM_PASSWORD=untrusted", "AUTH_CLIENT_ID=untrusted")
			} else {
				inputs = append(inputs, publicOrigin)
			}
			out, err := render(tc.file, inputs...).Output()
			if err != nil {
				t.Fatal(err)
			}
			var config struct {
				Name     string
				Networks map[string]struct {
					Internal bool
					Name     string
				}
				Services map[string]service
				Volumes  map[string]struct{ Name string }
				Secrets  map[string]struct{ File string }
			}
			if err := json.Unmarshal(out, &config); err != nil {
				t.Fatal(err)
			}
			app, ok := config.Services["tabletop"]
			env := app.Environment
			if !ok || config.Name != tc.project || env["TABLETOP_AUTH_PROVIDER"] != tc.provider || slices.Contains(app.Command, "-dev") != (tc.provider == "") {
				t.Fatal("incorrect local project, authentication or storage mode")
			}
			mongo := config.Services["mongo"]
			if mongo.Image != "mongo:8.0" || env["TABLETOP_MONGODB_URI"] != "mongodb://mongo:27017" || env["TABLETOP_MONGODB_DATABASE"] != "tabletop" || len(mongo.Healthcheck.Test) == 0 || app.DependsOn["mongo"].Condition != "service_healthy" {
				t.Fatal("app must wait for its bundled MongoDB and use the project database")
			}
			db := config.Networks["database"]
			if _, ok := mongo.Networks["database"]; !ok || len(mongo.Networks) != 1 || !db.Internal || !strings.HasPrefix(db.Name, tc.project+"_") {
				t.Fatal("MongoDB must be isolated on a private project network")
			}
			clientNetworks := app.Networks
			if tc.provider == "oidc" {
				if app.NetworkMode != "service:proxy" {
					t.Fatal("Keycloak app must share the proxy network namespace")
				}
				clientNetworks = config.Services["proxy"].Networks
			}
			if _, ok := clientNetworks["database"]; !ok {
				t.Fatal("app cannot reach MongoDB")
			}
			mounts := map[string]string{}
			for _, mount := range mongo.Volumes {
				if !mount.ReadOnly {
					mounts[mount.Target] = config.Volumes[mount.Source].Name
				}
			}
			if mounts["/data/db"] == "" || mounts["/data/configdb"] == "" || mounts["/data/db"] == mounts["/data/configdb"] {
				t.Fatal("MongoDB needs separate persistent data and configuration volumes")
			}
			for _, volume := range config.Volumes {
				if !strings.HasPrefix(volume.Name, tc.project+"_") {
					t.Fatal("shared volume outside the local project")
				}
			}
			if len(config.Services[tc.exposed].Ports) != 1 {
				t.Fatal("expected one local entry point")
			}
			for name, svc := range config.Services {
				for _, port := range svc.Ports {
					if name != tc.exposed || port.HostIP != "127.0.0.1" || port.Published != tc.port {
						t.Fatal("unexpected port exposure")
					}
				}
			}
			if tc.provider == "" {
				if len(config.Services) != 2 || len(app.Volumes) != 1 || app.Volumes[0].Target != "/app/data" {
					t.Fatal("development board must run only the app and MongoDB without credentials")
				}
				return
			}
			secret := env["AUTH_CLIENT_SECRET_FILE"]
			if tc.provider == "invite" {
				secret = env["TABLETOP_GM_PASSWORD_FILE"]
			}
			mounted := false
			for _, volume := range app.Volumes {
				if volume.ReadOnly && (secret == volume.Target || strings.HasPrefix(secret, volume.Target+"/")) {
					mounted = true
				}
			}
			for _, mount := range app.Secrets {
				if secret == mount.Target || secret == "/run/secrets/"+mount.Target || (mount.Target == "" && secret == "/run/secrets/"+mount.Source) {
					mounted = true
				}
			}
			origin := env["TABLETOP_WEBSOCKET_ALLOWED_ORIGINS"]
			if tc.provider == "invite" {
				if len(config.Services) != 2 || len(config.Volumes) != 3 || len(app.Volumes) != 1 || app.Volumes[0].Target != "/app/data" || config.Volumes[app.Volumes[0].Source].Name == "" {
					t.Fatal("invite requires only the app, MongoDB and their persistent volumes")
				}
				if !slices.Equal(app.Command, []string{"-invite-container"}) || app.Ports[0].Target != 18080 || origin != "http://127.0.0.1:"+tc.port {
					t.Fatal("invite origin must match the loopback port forwarding to the container listener")
				}
				if !mounted || secret != "/run/secrets/gm_password" || len(app.Secrets) != 1 || app.Secrets[0].Source != "gm_password" || !strings.HasSuffix(config.Secrets["gm_password"].File, "/secrets/gm_password") {
					t.Fatal("expected a mounted GM password file")
				}
				for key := range env {
					if key == "TABLETOP_GM_PASSWORD" || key == "TABLETOP_ADMIN_USER_IDS" || strings.HasPrefix(key, "AUTH_") || strings.HasPrefix(key, "OAUTH2_") || strings.HasPrefix(key, "OIDC_") {
						t.Fatalf("unexpected invite setting: %s", key)
					}
				}
				return
			}
			if !mounted || env["AUTH_CLIENT_SECRET"] != "" || env["TABLETOP_ADMIN_USER_IDS"] == "" || !strings.HasPrefix(origin, "https://") || env["AUTH_REDIRECT_URL"] != origin+"/auth/"+tc.provider+"/callback" {
				t.Fatal("expected mounted secret, admin IDs and matching OAuth callback")
			}
			if tc.provider == "discord" {
				if len(config.Services) != 2 || len(config.Volumes) != 3 || origin != "https://board.example" || env["AUTH_REDIRECT_URL"] != "https://board.example/auth/discord/callback" {
					t.Fatal("Discord must use external HTTPS, without a bundled proxy or certificate volume")
				}
			}
			if tc.provider == "oidc" {
				if !strings.HasSuffix(origin, ":"+tc.port) || config.Services["proxy"].Environment["TABLETOP_PORT"] != tc.port {
					t.Fatal("Keycloak origin and proxy listener must match the published port")
				}
				if env["OIDC_ISSUER_URL"] != "https://auth.localhost:"+tc.port+"/realms/tabletop" ||
					config.Services["keycloak"].Environment["KC_HOSTNAME"] != "https://auth.localhost:"+tc.port ||
					config.Services["keycloak"].Environment["TABLETOP_ORIGIN"] != origin {
					t.Fatal("Keycloak and imported clients must use the published port")
				}
				for _, obsolete := range []string{"accounts", "realm-import"} {
					if _, exists := config.Volumes[obsolete]; exists {
						t.Fatalf("obsolete generated-data volume: %s", obsolete)
					}
				}
				for _, svc := range config.Services {
					if strings.Contains(strings.Join(svc.Command, " "), "seed-keycloak") {
						t.Fatal("Python realm seeder still configured")
					}
				}
				keycloak := config.Services["keycloak"]
				if len(keycloak.Secrets) != 6 || len(app.Secrets) != 1 || app.Secrets[0].Source != "keycloak_client_secret" {
					t.Fatal("app and Keycloak must share the client-secret file; account passwords belong only to Keycloak")
				}
				for _, name := range []string{"client_secret", "root_password", "admin_password", "player_password", "guest_password", "idp_manager_password"} {
					key := "keycloak_" + name
					if !strings.HasSuffix(config.Secrets[key].File, "/secrets/"+key) || !slices.ContainsFunc(keycloak.Secrets, func(mount struct{ Source, Target string }) bool { return mount.Source == key }) {
						t.Fatalf("missing dedicated credential file or mount: %s", key)
					}
				}
				importMounted := false
				for _, volume := range keycloak.Volumes {
					if volume.Target == "/opt/keycloak/data/import/tabletop-realm.json" && volume.ReadOnly && strings.HasSuffix(volume.Source, "/compose/keycloak-realm.json") {
						importMounted = true
					}
				}
				if !importMounted {
					t.Fatal("Keycloak must load the checked-in native realm import read-only")
				}
			}
		})
	}
}
