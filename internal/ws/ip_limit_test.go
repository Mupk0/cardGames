package ws

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWSClientIP_noTrust(t *testing.T) {
	prev := wsTrustProxy
	InitWSClientIPTrust(false)
	t.Cleanup(func() { wsTrustProxy = prev })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.0.1:4444"
	req.Header.Set("X-Forwarded-For", "9.9.9.9")
	if got := WSClientIP(req); got != "192.168.0.1" {
		t.Fatalf("got %q", got)
	}
}

func TestWSClientIP_trustForwarded(t *testing.T) {
	prev := wsTrustProxy
	InitWSClientIPTrust(true)
	t.Cleanup(func() { wsTrustProxy = prev })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.0.1:4444"
	req.Header.Set("X-Forwarded-For", "8.8.8.8, 1.1.1.1")
	if got := WSClientIP(req); got != "8.8.8.8" {
		t.Fatalf("got %q", got)
	}
}

func TestWSIPConnLimit_probeCommitRelease(t *testing.T) {
	prevMax := wsMaxConnPerIP
	InitWSIPConnLimit(2)
	t.Cleanup(func() {
		InitWSIPConnLimit(0)
		wsIPCount.Lock()
		wsIPCount.byIP = make(map[string]int)
		wsIPCount.Unlock()
		InitWSIPConnLimit(prevMax)
	})

	ip := "203.0.113.1"
	if !wsProbeIP(ip, nil) {
		t.Fatal("first probe")
	}
	wsCommitIP(nil, ip)
	if !wsProbeIP(ip, nil) {
		t.Fatal("second probe")
	}
	wsCommitIP(nil, ip)
	if wsProbeIP(ip, nil) {
		t.Fatal("third probe should fail")
	}
	wsReleaseIP(ip)
	if !wsProbeIP(ip, nil) {
		t.Fatal("after release")
	}
}

func TestWSIPConnLimit_replaceSameIP(t *testing.T) {
	prevMax := wsMaxConnPerIP
	InitWSIPConnLimit(1)
	t.Cleanup(func() {
		InitWSIPConnLimit(0)
		wsIPCount.Lock()
		wsIPCount.byIP = make(map[string]int)
		wsIPCount.Unlock()
		InitWSIPConnLimit(prevMax)
	})

	ip := "203.0.113.9"
	wsCommitIP(nil, ip)
	rep := &SafeConnect{ClientIP: ip}
	if !wsProbeIP(ip, rep) {
		t.Fatal("replace same IP should free one slot in probe")
	}
}

func Test_wsProbeIP_unlimited(t *testing.T) {
	prevMax := wsMaxConnPerIP
	InitWSIPConnLimit(0)
	t.Cleanup(func() { InitWSIPConnLimit(prevMax) })
	for i := 0; i < 5; i++ {
		if !wsProbeIP("any", nil) {
			t.Fatalf("iter %d", i)
		}
	}
}
