package util

import (
	"net/http"
	"testing"
)

func TestClientIP_remoteAddrOnly(t *testing.T) {
	r := &http.Request{
		RemoteAddr: "192.168.1.2:12345",
		Header:     http.Header{"X-Forwarded-For": {"10.0.0.1"}},
	}
	if got := ClientIP(r, 0); got != "192.168.1.2" {
		t.Fatalf("got %q", got)
	}
}

func TestClientIP_trustForwarded(t *testing.T) {
	r := &http.Request{
		RemoteAddr: "192.168.1.2:12345",
		Header:     http.Header{"X-Forwarded-For": {" 10.0.0.1 , 10.0.0.2 "}},
	}
	if got := ClientIP(r, 1); got != "10.0.0.2" {
		t.Fatalf("got %q", got)
	}
}

func TestClientIP_trustForwardedEmptyFallsBack(t *testing.T) {
	r := &http.Request{
		RemoteAddr: "192.168.1.2:12345",
		Header:     http.Header{"X-Forwarded-For": {" , "}},
	}
	if got := ClientIP(r, 1); got != "192.168.1.2" {
		t.Fatalf("got %q", got)
	}
}

func TestClientIP_remoteAddrNoPort(t *testing.T) {
	r := &http.Request{RemoteAddr: "unix"}
	if got := ClientIP(r, 0); got != "unix" {
		t.Fatalf("got %q", got)
	}
}

func TestClientIP_forgedHeader(t *testing.T) {
	r := &http.Request{
		RemoteAddr: "192.168.1.2:12345",
		// The client sent the first header, the proxies added the rest.
		Header: http.Header{"X-Forwarded-For": {"1.1.1.1", "203.0.113.7, 10.0.0.9"}},
	}
	for proxies, want := range map[int]string{0: "192.168.1.2", 1: "10.0.0.9", 2: "203.0.113.7", 5: "192.168.1.2"} {
		if got := ClientIP(r, proxies); got != want {
			t.Errorf("%d proxies: got %q, want %q", proxies, got, want)
		}
	}
}

func TestRequestIP_usesTrustedProxies(t *testing.T) {
	r := &http.Request{RemoteAddr: "192.168.0.1:4444", Header: http.Header{"X-Forwarded-For": {"8.8.8.8, 1.1.1.1"}}}
	if got := RequestIP(r); got != "192.168.0.1" {
		t.Errorf("without a proxy: %q", got)
	}
	SetTrustedProxies(1)
	t.Cleanup(func() { SetTrustedProxies(0) })
	if got := RequestIP(r); got != "1.1.1.1" {
		t.Errorf("behind a proxy: %q", got)
	}
}

func TestLimitKey(t *testing.T) {
	for ip, want := range map[string]string{
		"203.0.113.7":          "203.0.113.7",
		"::ffff:203.0.113.7":   "203.0.113.7",
		"2001:db8:1:2::1":      "2001:db8:1:2::/64",
		"2001:db8:1:2:a:b:c:d": "2001:db8:1:2::/64",
		"2001:db8:1:3::1":      "2001:db8:1:3::/64",
		"fe80::1%eth0":         "fe80::/64",
		"not an address":       "not an address",
	} {
		if got := LimitKey(ip); got != want {
			t.Errorf("LimitKey(%q) = %q, want %q", ip, got, want)
		}
	}
}
