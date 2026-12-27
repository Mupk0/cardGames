// Package util provides ClientIP for rate limiting and connection caps.
package util

import (
	"net"
	"net/http"
	"net/netip"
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

// LimitKey returns what per-client limits count for an address. A home or a server usually gets a whole /64
// network of IPv6 addresses and can change them at will, so the network counts as one client.
func LimitKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}
	return netip.PrefixFrom(addr, 64).Masked().String()
}
