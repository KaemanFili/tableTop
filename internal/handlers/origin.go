package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"tableTop/main/internal/boardorigin"
)

// OriginPolicy checks whether a WebSocket handshake's Origin is trusted.
// It does not authenticate the client or authorize tabletop access.
type OriginPolicy func(*http.Request) bool

// NewOriginPolicy compiles a concurrency-safe checker from comma-separated HTTPS
// origins. Outside dev, missing or invalid configuration returns an error; request
// Host, backend TLS, and forwarding headers cannot grant origin trust. In dev,
// raw is ignored and valid HTTP(S) origins must match the request authority.
// Both modes accept a missing Origin, but reject invalid or repeated values.
func NewOriginPolicy(raw string, dev bool) (OriginPolicy, error) {
	allowed := make(map[string]struct{})
	if !dev {
		if strings.TrimSpace(raw) == "" {
			return nil, errors.New("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS is required outside -dev")
		}
		for i, entry := range strings.Split(raw, ",") {
			origin, err := boardorigin.Parse(strings.TrimSpace(entry))
			if err != nil {
				return nil, fmt.Errorf("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS entry %d: %w", i+1, err)
			}
			if !strings.HasPrefix(origin, "https://") {
				return nil, fmt.Errorf("TABLETOP_WEBSOCKET_ALLOWED_ORIGINS entry %d must use HTTPS", i+1)
			}
			allowed[origin] = struct{}{}
		}
	}
	return originChecker(allowed, dev), nil
}

// NewInviteOriginPolicy trusts only the configured invite origin, never Host.
func NewInviteOriginPolicy(raw string) (OriginPolicy, error) {
	origin, err := boardorigin.Invite(raw)
	if err != nil {
		return nil, err
	}
	return originChecker(map[string]struct{}{origin: {}}, false), nil
}

func originChecker(allowed map[string]struct{}, dev bool) OriginPolicy {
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
		origin, err := boardorigin.Parse(value)
		if err != nil {
			return false
		}
		if dev {
			scheme, _, _ := strings.Cut(origin, "://")
			target, err := boardorigin.Parse(scheme + "://" + r.Host)
			return err == nil && target == origin
		}
		_, ok := allowed[origin]
		return ok
	}
}
