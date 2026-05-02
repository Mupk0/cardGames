package ws

import (
	"net/http"
	"sync"

	"github.com/example/cardgame-backend/internal/util"
)

var (
	wsMaxConnPerIP int
	wsIPCount      = struct {
		sync.Mutex
		byIP map[string]int
	}{byIP: make(map[string]int)}
	wsTrustProxy bool
)

// InitWSClientIPTrust sets whether X-Forwarded-For is trusted (same as HTTP config).
func InitWSClientIPTrust(trust bool) {
	wsTrustProxy = trust
}

// InitWSIPConnLimit sets max concurrent WebSocket connections per client IP (0 = unlimited).
func InitWSIPConnLimit(max int) {
	wsMaxConnPerIP = max
}

// wsProbeIP checks whether one more connection for clientIP is allowed, accounting for replacing oldConn (same player).
func wsProbeIP(clientIP string, replace *SafeConnect) bool {
	if wsMaxConnPerIP <= 0 {
		return true
	}
	wsIPCount.Lock()
	defer wsIPCount.Unlock()
	n := wsIPCount.byIP[clientIP]
	if replace != nil && replace.ClientIP == clientIP {
		n--
	}
	return n < wsMaxConnPerIP
}

// wsCommitIP updates per-IP counts after a successful upgrade: removes replace's IP slot, adds newIP.
func wsCommitIP(replace *SafeConnect, newIP string) {
	if wsMaxConnPerIP <= 0 {
		return
	}
	wsIPCount.Lock()
	defer wsIPCount.Unlock()
	if replace != nil && replace.ClientIP != "" {
		decLocked(replace.ClientIP)
	}
	if newIP != "" {
		incLocked(newIP)
	}
}

// wsReleaseIP decrements when a connection fully closes.
func wsReleaseIP(ip string) {
	if wsMaxConnPerIP <= 0 || ip == "" {
		return
	}
	wsIPCount.Lock()
	defer wsIPCount.Unlock()
	decLocked(ip)
}

func incLocked(ip string) {
	wsIPCount.byIP[ip]++
}

func decLocked(ip string) {
	n := wsIPCount.byIP[ip]
	if n <= 1 {
		delete(wsIPCount.byIP, ip)
	} else {
		wsIPCount.byIP[ip] = n - 1
	}
}

// WSClientIP returns the client IP for WebSocket limits using the same trust policy as HTTP.
func WSClientIP(r *http.Request) string {
	return util.ClientIP(r, wsTrustProxy)
}
