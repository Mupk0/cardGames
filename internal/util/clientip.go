// Package util provides ClientIP for rate limiting and connection caps.
package util

import (
	"net"
	"net/http"
	"strings"
)

// trustedProxies mirrors config TRUST_PROXY for RequestIP.
var trustedProxies int

// SetTrustedProxies sets how many reverse proxies stand in front of the server (0 = none).
func SetTrustedProxies(n int) {
	trustedProxies = n
}

// RequestIP returns the client address according to the configured number of trusted proxies.
func RequestIP(r *http.Request) string {
	return ClientIP(r, trustedProxies)
}

// ClientIP returns the client address used for per-IP limits.
//
// Every proxy appends the address it received the request from to X-Forwarded-For, so only the last
// entries, one per trusted proxy, are reliable; everything before them may be forged by the client.
// Without trusted proxies the header is ignored.
func ClientIP(r *http.Request, proxies int) string {
	if proxies > 0 {
		hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if len(hops) >= proxies {
			if ip := strings.TrimSpace(hops[len(hops)-proxies]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
