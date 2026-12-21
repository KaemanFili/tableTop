package compose_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Render the actual production wrapper from outside the repository, without a
// daemon or the developer's .env. Placeholder credentials are never used online.
func TestProductionDiscordComposeRendering(t *testing.T) {
	if err := exec.Command("docker", "compose", "version").Run(); err != nil {
		t.Skip("requires Docker Compose v2")
	}
	wrapper, err := filepath.Abs("compose.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		flags        []string
		host, tunnel bool
	}{
		{name: "default"},
		{name: "host-data", flags: []string{"-host-data"}, host: true},
		{name: "tunnel", flags: []string{"-tunnel"}, tunnel: true},
		{name: "host-data-tunnel", flags: []string{"-host-data", "-tunnel"}, host: true, tunnel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{wrapper}, tc.flags...)
			args = append(args, "--env-file", os.DevNull, "--profile", "maintenance", "config", "--format", "json")
			cmd := exec.Command("sh", args...)
			cmd.Dir = t.TempDir()
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + cmd.Dir,
				"AUTH_CLIENT_ID=test-client", "AUTH_REDIRECT_URL=https://board.example/auth/discord/callback",
				"TABLETOP_ADMIN_USER_IDS=123", "TABLETOP_WEBSOCKET_ALLOWED_ORIGINS=https://board.example",
				"TABLETOP_UID=1000", "TABLETOP_GID=1000", "TABLETOP_DATA_VOLUME=validation-board"}
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			type mount struct{ Type, Source, Target string }
			type service struct {
				Image       string
				Command     []string
				Environment map[string]string
				Volumes     []mount
				Secrets     []struct{ Source string }
				Ports       []struct {
					HostIP    string `json:"host_ip"`
					Published string
				}
			}
			var config struct {
				Name     string
				Services map[string]service
				Volumes  map[string]struct{ Name string }
				Secrets  map[string]struct{ File string }
			}
			if err := json.Unmarshal(out, &config); err != nil {
				t.Fatal(err)
			}
			app := config.Services["tabletop"]
			env := app.Environment
			if config.Name != "tabletop" || app.Image != "tabletop-tabletop" || len(app.Command) != 0 {
				t.Fatal("wrapper selected a local/development deployment instead of production")
			}
			for key, want := range map[string]string{
				"TABLETOP_AUTH_PROVIDER": "discord", "AUTH_CLIENT_ID": "test-client",
				"AUTH_REDIRECT_URL":       "https://board.example/auth/discord/callback",
				"TABLETOP_ADMIN_USER_IDS": "123", "TABLETOP_WEBSOCKET_ALLOWED_ORIGINS": "https://board.example",
				"AUTH_CLIENT_SECRET_FILE": "/run/secrets/oauth2_client_secret",
				"TABLETOP_MONGODB_URI":    "mongodb://mongo:27017",
			} {
				if env[key] != want {
					t.Errorf("%s = %q, want %q", key, env[key], want)
				}
			}
			if len(app.Ports) != 1 || app.Ports[0].HostIP != "127.0.0.1" || app.Ports[0].Published != "18080" {
				t.Fatal("production loopback port changed")
			}
			if len(app.Secrets) != 1 || app.Secrets[0].Source != "oauth2_client_secret" ||
				config.Secrets["oauth2_client_secret"].File != filepath.Join(filepath.Dir(wrapper), "secrets", "oauth2_client_secret") {
				t.Fatal("production secret mount/path changed")
			}
			for name, target := range map[string]string{"tabletop": "/app/data", "maintenance": "/data"} {
				mounts := config.Services[name].Volumes
				if len(mounts) != 1 || mounts[0].Target != target {
					t.Fatalf("unexpected %s mounts: %+v", name, mounts)
				}
				if tc.host {
					if mounts[0].Type != "bind" || mounts[0].Source != filepath.Join(filepath.Dir(filepath.Dir(wrapper)), "data") {
						t.Fatal("host data path changed")
					}
				} else if mounts[0].Type != "volume" || mounts[0].Source != "tabletop-data" || config.Volumes["tabletop-data"].Name != "validation-board" {
					t.Fatal("app/maintenance volume mismatch")
				}
			}
			_, hasMongo := config.Services["mongo"]
			_, hasTunnel := config.Services["cloudflared"]
			if !hasMongo || hasTunnel != tc.tunnel {
				t.Fatal("production database/tunnel services changed")
			}
		})
	}
}

// Run rebuild.sh itself with inert tools: no binary replacement, Docker build,
// daemon access or credentials. Assert CWD, image tag and failure short-circuiting.
func TestProductionRebuildScript(t *testing.T) {
	script, err := filepath.Abs("rebuild.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, fail := range []string{"", "info", "go", "build"} {
		t.Run("failure-"+fail, func(t *testing.T) {
			root := t.TempDir()
			logPath := filepath.Join(root, "calls")
			stub := `#!/bin/sh
set -eu
printf '%s|%s|%s|%s|%s\n' "${0##*/}" "$PWD" "$*" "${CGO_ENABLED:-}" "${DOCKER_BUILDKIT:-}" >> "$TEST_REBUILD_LOG"
case "${0##*/}:$1" in
 docker:info) [ "$TEST_REBUILD_FAIL" != info ];;
 docker:build) [ "$TEST_REBUILD_FAIL" != build ];;
 go:build) [ "$TEST_REBUILD_FAIL" != go ];;
 *) exit 99;;
esac
`
			for _, tool := range []string{"docker", "go"} {
				if err := os.WriteFile(filepath.Join(root, tool), []byte(stub), 0700); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("sh", script)
			cmd.Dir = root
			cmd.Env = []string{"PATH=" + root + string(os.PathListSeparator) + os.Getenv("PATH"), "TEST_REBUILD_LOG=" + logPath, "TEST_REBUILD_FAIL=" + fail}
			out, err := cmd.CombinedOutput()
			if (err != nil) != (fail != "") {
				t.Fatalf("unexpected result: %v %s", err, out)
			}
			log, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(log)), "\n")
			count := 3
			if fail == "info" {
				count = 1
			}
			if fail == "go" {
				count = 2
			}
			if len(lines) != count {
				t.Fatalf("failed stage did not stop rebuild: %s", log)
			}
			project := filepath.Dir(filepath.Dir(script))
			if len(lines) > 1 && lines[1] != "go|"+project+"|build -trimpath -ldflags=-s -w -o main .|0|" {
				t.Fatalf("wrong local build: %s", log)
			}
			if len(lines) > 2 && lines[2] != "docker|"+project+"|build -f compose/Dockerfile -t tabletop-tabletop .||0" {
				t.Fatalf("wrong production image build: %s", log)
			}
		})
	}
}

func TestUtilityShellSyntax(t *testing.T) {
	scripts, err := filepath.Glob("*.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, script := range scripts {
		t.Run(script, func(t *testing.T) {
			if out, err := exec.Command("sh", "-n", script).CombinedOutput(); err != nil {
				t.Fatalf("shell syntax: %v %s", err, out)
			}
		})
	}
}
