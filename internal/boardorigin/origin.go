// Package boardorigin validates and serializes browser origins for the board.
package boardorigin

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// Invite returns the single browser origin used for invite links, form posts
// and WebSockets. Only the local preview may use HTTP.
func Invite(raw string) (string, error) {
	origin, err := parse(raw, true)
	if err != nil {
		return "", errors.New("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS must be one HTTPS origin or a local http://127.0.0.1 or http://localhost origin in invite mode")
	}
	return origin, nil
}

// Parse normalizes an HTTP(S) origin without imposing an invite-mode policy.
func Parse(raw string) (string, error) {
	return parse(raw, false)
}

func parse(raw string, invite bool) (string, error) {
	invalid := errors.New("must be a serialized HTTP(S) origin with a valid host and optional port")
	scheme, authority, ok := strings.Cut(raw, "://")
	scheme = strings.ToLower(scheme)
	if !ok || (scheme != "http" && scheme != "https") || authority == "" || strings.IndexFunc(raw, unicode.IsSpace) >= 0 || strings.ContainsAny(authority, "/?#@,%\\*") {
		return "", invalid
	}
	u, err := url.Parse(scheme + "://" + authority)
	if err != nil || u.Host != authority || strings.HasSuffix(authority, ":") {
		return "", invalid
	}
	host := u.Hostname()
	if addr, err := netip.ParseAddr(host); err == nil {
		if addr.Zone() != "" || addr.Is6() != strings.HasPrefix(authority, "[") {
			return "", invalid
		}
		host = addr.String()
		if addr.Is4In6() {
			// Browsers serialize mapped IPv4 as hex groups, not dotted decimal.
			v4 := addr.As4()
			host = fmt.Sprintf("::ffff:%x:%x", binary.BigEndian.Uint16(v4[:2]), binary.BigEndian.Uint16(v4[2:]))
		}
		if addr.Is6() {
			host = "[" + host + "]"
		}
	} else {
		if strings.ContainsAny(authority, "[]") || !validOriginDNSHost(host) {
			return "", invalid
		}
		host = strings.ToLower(host)
		if invite && endsInNumber(host) {
			return "", invalid
		}
	}
	if invite && scheme == "http" && host != "127.0.0.1" && host != "localhost" {
		return "", invalid
	}
	if text := u.Port(); text != "" {
		n, err := strconv.ParseUint(text, 10, 16)
		if err != nil || n == 0 {
			return "", invalid
		}
		if !(scheme == "https" && n == 443 || scheme == "http" && n == 80) {
			host += ":" + strconv.FormatUint(n, 10)
		}
	}
	return scheme + "://" + host, nil
}

// Browsers treat these DNS-looking names as IPv4 (e.g. 127.1 or 0x7f000001)
// or reject them. Only accept IPv4 already parsed by netip above in invite mode.
func endsInNumber(host string) bool {
	last := host[strings.LastIndexByte(host, '.')+1:]
	if hex, ok := strings.CutPrefix(last, "0x"); ok {
		return strings.Trim(hex, "0123456789abcdef") == ""
	}
	return strings.Trim(last, "0123456789") == ""
}

func validOriginDNSHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := range len(label) {
			c := label[i]
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
				return false
			}
		}
	}
	return true
}
