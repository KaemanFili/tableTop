package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tableTop/main/internal/app/model"
)

func TestOriginPolicyConfiguration(t *testing.T) {
	invalid := []string{
		"", " ", ",", "https://board.example,", ",https://board.example",
		"https://board.example,,https://other.example", "http://board.example", "http://localhost",
		"https://board.example,http://other.example", "https://board.example,null",
		"null", "https://", "https://%", "https://user@board.example", "https://board.example/",
		"https://board.example?", "https://board.example#", "https://board.example?x=1", "https://board.example#x",
		"https://*.example", "https://board.example.", "https://bad_host.example", "https://-bad.example",
		"https://bad-.example", "https://board..example", "https://bøard.example", "https://board.example:0",
		"https://board.example:65536", "https://board.example:-1", "https://board.example:abc", "https://board.example:",
		"https://board.example:443:443", "https://[fe80::1%25eth0]", "https://[not-an-ip]", "https://[127.0.0.1]",
		"https://::1", "https://board.example\\evil", "https://board.example evil", "wss://board.example",
		"https://" + strings.Repeat("a", 64) + ".example", "https://" + strings.Repeat("a.", 127) + "a",
	}
	for _, raw := range invalid {
		t.Run(raw, func(t *testing.T) {
			policy, err := NewOriginPolicy(raw, false)
			if err == nil || policy != nil || !strings.Contains(err.Error(), "TABLETOP_WEBSOCKET_ALLOWED_ORIGINS") {
				t.Fatalf("invalid configuration returned policy=%v error=%v", policy != nil, err)
			}
		})
	}
	for _, raw := range []string{
		"https://board.example", " HTTPS://Board.Example:443 , https://board.example ",
		"https://board.example:1,https://board.example:65535", "https://127.0.0.1,https://[2001:db8::1]",
		"https://xn--bcher-kva.example",
	} {
		t.Run(raw, func(t *testing.T) {
			if policy, err := NewOriginPolicy(raw, false); err != nil || policy == nil {
				t.Fatalf("valid configuration returned policy=%v error=%v", policy != nil, err)
			}
		})
	}
}

func TestOriginPolicyProduction(t *testing.T) {
	policy, err := NewOriginPolicy(" HTTPS://Board.Example:443 ,https://board.example,https://[2001:db8::1]:8443,https://127.0.0.1:444,https://xn--bcher-kva.example", false)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		header http.Header
		allow  bool
	}{
		{"absent", nil, true},
		{"matching", http.Header{"Origin": {"https://board.example"}}, true},
		{"case and default port", http.Header{"Origin": {"HTTPS://BOARD.EXAMPLE:443"}}, true},
		{"canonical IPv6", http.Header{"Origin": {"https://[2001:0DB8:0:0:0:0:0:1]:8443"}}, true},
		{"IPv4", http.Header{"Origin": {"https://127.0.0.1:444"}}, true},
		{"punycode", http.Header{"Origin": {"https://xn--bcher-kva.example"}}, true},
		{"lowercase header key", http.Header{"origin": {"https://board.example"}}, true},
		{"foreign host", http.Header{"Origin": {"https://other.example"}}, false},
		{"HTTP", http.Header{"Origin": {"http://board.example"}}, false},
		{"HTTP explicit port", http.Header{"Origin": {"http://board.example:443"}}, false},
		{"wrong port", http.Header{"Origin": {"https://board.example:8443"}}, false},
		{"wrong IPv6 port", http.Header{"Origin": {"https://[2001:db8::1]"}}, false},
		{"subdomain", http.Header{"Origin": {"https://sub.board.example"}}, false},
		{"suffix", http.Header{"Origin": {"https://board.example.evil"}}, false},
		{"present empty", http.Header{"Origin": {""}}, false},
		{"present nil", http.Header{"Origin": nil}, false},
		{"null", http.Header{"Origin": {"null"}}, false},
		{"malformed", http.Header{"Origin": {"https://%"}}, false},
		{"repeated matching", http.Header{"Origin": {"https://board.example", "https://board.example"}}, false},
		{"repeated foreign", http.Header{"Origin": {"https://board.example", "https://other.example"}}, false},
		{"mixed case duplicate headers", http.Header{"Origin": {"https://board.example"}, "origin": {"https://board.example"}}, false},
		{"comma list", http.Header{"Origin": {"https://board.example,https://board.example"}}, false},
		{"space list", http.Header{"Origin": {"https://board.example https://board.example"}}, false},
		{"userinfo", http.Header{"Origin": {"https://user@board.example"}}, false},
		{"path", http.Header{"Origin": {"https://board.example/"}}, false},
		{"encoded path", http.Header{"Origin": {"https://board.example%2f"}}, false},
		{"query", http.Header{"Origin": {"https://board.example?"}}, false},
		{"fragment", http.Header{"Origin": {"https://board.example#"}}, false},
		{"leading whitespace", http.Header{"Origin": {" https://board.example"}}, false},
		{"trailing whitespace", http.Header{"Origin": {"https://board.example\t"}}, false},
		{"unicode whitespace", http.Header{"Origin": {"https://board.example\u00a0"}}, false},
		{"trailing dot", http.Header{"Origin": {"https://board.example."}}, false},
		{"zone", http.Header{"Origin": {"https://[2001:db8::1%25eth0]:8443"}}, false},
		{"forwarded spoof", http.Header{"Origin": {"http://other.example"}, "X-Forwarded-Host": {"board.example"}, "X-Forwarded-Proto": {"https"}}, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://internal.example/ws", nil)
			r.Header = test.header
			if got := policy(r); got != test.allow {
				t.Fatalf("allowed=%v, want %v", got, test.allow)
			}
		})
	}
}

func TestOriginPolicyDevelopment(t *testing.T) {
	policy, err := NewOriginPolicy("not a production allowlist,http://%", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, host, origin string
		allow              bool
	}{
		{"HTTP default", "localhost", "http://localhost:80", true},
		{"HTTPS default", "localhost:443", "https://LOCALHOST", true},
		{"explicit port", "localhost:18080", "http://localhost:18080", true},
		{"IPv4", "127.0.0.1:18080", "http://127.0.0.1:18080", true},
		{"IPv6", "[::1]:18080", "http://[0:0:0:0:0:0:0:1]:18080", true},
		{"wrong host", "localhost", "http://other.example", false},
		{"wrong port", "localhost:18080", "http://localhost:18081", false},
		{"scheme port mismatch", "localhost:80", "https://localhost", false},
		{"path", "localhost", "http://localhost/", false},
		{"null", "localhost", "null", false},
		{"empty present", "localhost", "", false},
		{"invalid target", "user@localhost", "http://localhost", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://localhost/ws", nil)
			r.Host = test.host
			r.Header.Set("Origin", test.origin)
			r.Header.Set("X-Forwarded-Host", "localhost")
			r.Header.Set("X-Forwarded-Proto", "https")
			if got := policy(r); got != test.allow {
				t.Fatalf("allowed=%v, want %v", got, test.allow)
			}
		})
	}
	if !policy(httptest.NewRequest("GET", "http://localhost/ws", nil)) {
		t.Fatal("development rejected an absent Origin")
	}
}

func TestWebSocketOriginConstructorRejectsNil(t *testing.T) {
	if handler, err := NewWebSocketHandlerWithOriginPolicy(model.NewState(), nil); err == nil || handler != nil {
		t.Fatalf("nil policy returned handler=%v error=%v", handler != nil, err)
	}
}
