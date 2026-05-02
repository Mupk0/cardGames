// Package util provides ClientIP for rate limiting and connection caps.
package util

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP returns the client address used for per-IP limits.
// When trustForwarded is true, the first hop in X-Forwarded-For is used (typical behind a trusted reverse proxy).
// Otherwise only RemoteAddr is used — clients must not be able to spoof X-Forwarded-For in that mode.
func ClientIP(r *http.Request, trustForwarded bool) string {
	if trustForwarded {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			if len(parts) > 0 {
				ip := strings.TrimSpace(parts[0])
				if ip != "" {
					return ip
				}
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
