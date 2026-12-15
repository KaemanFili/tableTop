package main

import (
	"flag"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSocketOriginStartupValidationPrecedesDependencies(t *testing.T) {
	for _, raw := range []string{"", " ", "http://localhost", "https://board.example,", "https://%"} {
		t.Run(raw, func(t *testing.T) {
			t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", raw)
			t.Setenv("TABLETOP_STORAGE_LIMIT_BYTES", "not-a-number")
			previousFlags, previousArgs := flag.CommandLine, os.Args
			flag.CommandLine = flag.NewFlagSet("origin-startup-test", flag.ContinueOnError)
			os.Args = []string{"tabletop"}
			t.Cleanup(func() {
				flag.CommandLine, os.Args = previousFlags, previousArgs
			})
			err := run()
			if err == nil || !strings.Contains(err.Error(), "configure WebSocket origins") || !strings.Contains(err.Error(), "TABLETOP_WEBSOCKET_ALLOWED_ORIGINS") {
				t.Fatalf("startup did not reject origins before other dependencies: %v", err)
			}
		})
	}
}

func TestSocketOriginConfiguration(t *testing.T) {
	t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", "https://board.example,https://alias.example:8443")
	policy, err := configureSocketOriginPolicy(false)
	if err != nil || policy == nil {
		t.Fatalf("configured policy=%v error=%v", policy != nil, err)
	}
	request := httptest.NewRequest("GET", "http://internal.example/ws", nil)
	request.Header.Set("Origin", "https://board.example")
	if !policy(request) {
		t.Fatal("configured HTTPS origin rejected over internal HTTP")
	}
	request.Header.Set("Origin", "http://board.example")
	if policy(request) {
		t.Fatal("normal mode accepted HTTP origin")
	}
	t.Setenv("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS", "invalid,http://%")
	dev, err := configureSocketOriginPolicy(true)
	if err != nil || dev == nil {
		t.Fatalf("explicit dev did not ignore invalid production config: %v", err)
	}
	request.Host = "localhost:18080"
	request.Header.Set("Origin", "http://localhost:18080")
	if !dev(request) {
		t.Fatal("explicit dev rejected same-host HTTP")
	}
	request.Header.Set("Origin", "http://other.example:18080")
	if dev(request) {
		t.Fatal("explicit dev accepted foreign host")
	}
	request.Header.Del("Origin")
	if !dev(request) || !policy(request) {
		t.Fatal("missing Origin is not supported")
	}
}

func TestDevelopmentRequiresExplicitFlag(t *testing.T) {
	for _, name := range []string{"OAUTH2_CLIENT_ID", "OAUTH2_CLIENT_SECRET", "OAUTH2_CLIENT_SECRET_FILE", "OAUTH2_REDIRECT_URL", "TABLETOP_ADMIN_USER_IDS"} {
		t.Setenv(name, "")
	}
	root := t.TempDir()
	if _, err := configureAuthentication(false, root, nil); err == nil {
		t.Fatal("normal startup allowed missing server access settings")
	}
	t.Setenv("TABLETOP_ADMIN_USER_IDS", "123")
	if _, err := configureAuthentication(false, root, nil); err == nil {
		t.Fatal("administrator IDs allowed missing OAuth settings")
	}
	// Explicit development ignores OAuth secrets, even an unreadable path.
	t.Setenv("OAUTH2_CLIENT_SECRET_FILE", "/missing/oauth2-secret")
	if manager, err := configureAuthentication(true, root, nil); err != nil || manager != nil {
		t.Fatalf("explicit development startup: %v", err)
	}
}
