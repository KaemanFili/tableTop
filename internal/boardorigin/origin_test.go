package boardorigin

import "testing"

func TestInvite(t *testing.T) {
	for _, test := range []struct{ raw, want string }{
		{"HTTPS://Board.Example:443", "https://board.example"},
		{"https://board.example:08443", "https://board.example:8443"},
		{"https://[2001:0DB8:0:0:0:0:0:1]:08443", "https://[2001:db8::1]:8443"},
		{"https://[::ffff:1.2.3.4]", "https://[::ffff:102:304]"},
		{"http://LOCALHOST:00080", "http://localhost"},
		{"http://127.0.0.1:018080", "http://127.0.0.1:18080"},
	} {
		if got, err := Invite(test.raw); err != nil || got != test.want {
			t.Errorf("Invite(%q) = %q, %v; want %q", test.raw, got, err, test.want)
		}
	}
}

func TestInviteRejectsInvalidOrigins(t *testing.T) {
	for _, raw := range []string{
		"", "null", "board.example", "https://", "ws://localhost", "https://board.example/",
		"https://board.example?", "https://board.example#", "https://user@board.example",
		" https://board.example", "https://board.example ", "https://board.example,https://other.example",
		"https://*.example", "https://bad_host", "https://board.example:", "https://board.example:000",
		"https://board.example:65536", "https://board.example:80:443", "https://[127.0.0.1]",
		"https://::1", "https://[fe80::1%25eth0]", "https://127.1", "https://0177.0.0.1",
		"https://0X7F000001", "https://2130706433", "https://board.123", "https://999.0.0.1",
		"http://board.example", "http://localhost.example", "http://127.0.0.2", "http://[::1]",
	} {
		if got, err := Invite(raw); err == nil || got != "" {
			t.Errorf("Invite(%q) = %q, %v; want rejection", raw, got, err)
		}
	}
}
