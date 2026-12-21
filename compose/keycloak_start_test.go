package compose_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Run a sandbox copy of the real entrypoint, changing only absolute container
// paths. The fake Keycloak executable asserts its environment without printing
// credential values. No Docker daemon or user's credential files are accessed.
func TestKeycloakSecretEntrypoint(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("requires bash")
	}
	script, err := os.ReadFile("keycloak-start.sh")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"client_secret", "root_password", "admin_password", "player_password", "guest_password", "idp_manager_password"}
	for _, tc := range []struct {
		name, bad string
		missing   bool
	}{
		{name: "valid"}, {name: "missing", missing: true}, {name: "empty", bad: ""},
		{name: "invalid-json-characters", bad: "bad\"value\\with\nnewline"},
		{name: "embedded-nul", bad: strings.Repeat("a", 32) + "\x00" + strings.Repeat("a", 32)},
		{name: "extra-newline", bad: strings.Repeat("a", 64) + "\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			secretDir := filepath.Join(dir, "secrets")
			if err := os.Mkdir(secretDir, 0700); err != nil {
				t.Fatal(err)
			}
			value := strings.Repeat("a", 64)
			for _, name := range names {
				if name == "root_password" && tc.missing {
					continue
				}
				content := value + "\n"
				if name == "root_password" && tc.name != "valid" {
					content = tc.bad
				}
				if err := os.WriteFile(filepath.Join(secretDir, "keycloak_"+name), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			fake := filepath.Join(dir, "kc.sh")
			stub := `#!/bin/bash
set -euo pipefail
printf 'keycloak-started\n'
[[ "$*" == "start-dev --import-realm" ]]
for variable in TABLETOP_CLIENT_SECRET TABLETOP_ROOT_PASSWORD TABLETOP_ADMIN_PASSWORD TABLETOP_PLAYER_PASSWORD TABLETOP_GUEST_PASSWORD TABLETOP_IDP_MANAGER_PASSWORD; do
    [[ "${!variable}" == "$TEST_EXPECTED_VALUE" ]]
done
`
			if err := os.WriteFile(fake, []byte(stub), 0700); err != nil {
				t.Fatal(err)
			}
			sandbox := strings.ReplaceAll(string(script), "/run/secrets", secretDir)
			sandbox = strings.ReplaceAll(sandbox, "/opt/keycloak/bin/kc.sh", fake)
			entry := filepath.Join(dir, "entrypoint.sh")
			if err := os.WriteFile(entry, []byte(sandbox), 0700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", entry)
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "TEST_EXPECTED_VALUE=" + value}
			out, err := cmd.CombinedOutput()
			if tc.name == "valid" {
				if err != nil || string(out) != "keycloak-started\n" {
					t.Fatalf("entrypoint: %v %s", err, out)
				}
			} else if err == nil || strings.Contains(string(out), "keycloak-started") {
				t.Fatal("invalid secret did not stop Keycloak startup")
			}
			if strings.Contains(string(out), value) || (tc.bad != "" && strings.Contains(string(out), tc.bad)) {
				t.Fatal("entrypoint logged credential content")
			}
		})
	}
}
