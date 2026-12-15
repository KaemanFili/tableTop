package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// OriginPolicy checks whether a WebSocket handshake's Origin is trusted.
// It does not authenticate the client or authorize tabletop access.
type OriginPolicy func(*http.Request) bool

type socketOrigin struct {
	scheme string
	host   string
	port   uint16
}

// NewOriginPolicy compiles a concurrency-safe checker from comma-separated HTTPS
// origins. Outside dev, missing or invalid configuration returns an error; request
// Host, backend TLS, and forwarding headers cannot grant origin trust. In dev,
// raw is ignored and valid HTTP(S) origins must match the request authority.
// Both modes accept a missing Origin, but reject invalid or repeated values.
func NewOriginPolicy(raw string, dev bool) (OriginPolicy, error) {
	allowed := make(map[socketOrigin]struct{})
	if !dev {
		if strings.TrimSpace(raw) == "" {
			return nil, errors.New("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS is required outside -dev")
		}
		for i, entry := range strings.Split(raw, ",") {
			origin, err := parseSocketOrigin(strings.TrimSpace(entry))
			if err != nil {
				return nil, fmt.Errorf("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS entry %d: %w", i+1, err)
			}
			if origin.scheme != "https" {
				return nil, fmt.Errorf("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS entry %d must use HTTPS", i+1)
			}
			allowed[origin] = struct{}{}
		}
	}
	return func(r *http.Request) bool {
		present, count, value := false, 0, ""
		for key, values := range r.Header {
			if strings.EqualFold(key, "Origin") {
				present = true
				count += len(values)
				if len(values) == 1 {
					value = values[0]
				}
			}
		}
		if !present {
			return true
		}
		if count != 1 {
			return false
		}
		origin, err := parseSocketOrigin(value)
		if err != nil {
			return false
		}
		if dev {
			target, err := parseSocketOrigin(origin.scheme + "://" + r.Host)
			return err == nil && target == origin
		}
		_, ok := allowed[origin]
		return ok
	}, nil
}

func parseSocketOrigin(raw string) (socketOrigin, error) {
	invalid := errors.New("must be a serialized HTTP(S) origin with a valid host and optional port")
	scheme, authority, ok := strings.Cut(raw, "://")
	scheme = strings.ToLower(scheme)
	if !ok || (scheme != "http" && scheme != "https") || authority == "" || strings.IndexFunc(raw, unicode.IsSpace) >= 0 || strings.ContainsAny(authority, "/?#@,%\\*") {
		return socketOrigin{}, invalid
	}
	u, err := url.Parse(scheme + "://" + authority)
	if err != nil || u.Host != authority || strings.HasSuffix(authority, ":") {
		return socketOrigin{}, invalid
	}
	host := u.Hostname()
	if addr, err := netip.ParseAddr(host); err == nil {
		if addr.Zone() != "" || addr.Is6() != strings.HasPrefix(authority, "[") {
			return socketOrigin{}, invalid
		}
		host = addr.String()
	} else {
		if strings.ContainsAny(authority, "[]") || !validOriginDNSHost(host) {
			return socketOrigin{}, invalid
		}
		host = strings.ToLower(host)
	}
	port := uint16(443)
	if scheme == "http" {
		port = 80
	}
	if text := u.Port(); text != "" {
		n, err := strconv.ParseUint(text, 10, 16)
		if err != nil || n == 0 {
			return socketOrigin{}, invalid
		}
		port = uint16(n)
	}
	return socketOrigin{scheme: scheme, host: host, port: port}, nil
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
