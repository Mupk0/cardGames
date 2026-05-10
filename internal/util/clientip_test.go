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
	if got := ClientIP(r, false); got != "192.168.1.2" {
		t.Fatalf("got %q", got)
	}
}

func TestClientIP_trustForwarded(t *testing.T) {
	r := &http.Request{
		RemoteAddr: "192.168.1.2:12345",
		Header:     http.Header{"X-Forwarded-For": {" 10.0.0.1 , 10.0.0.2 "}},
	}
	if got := ClientIP(r, true); got != "10.0.0.1" {
		t.Fatalf("got %q", got)
	}
}

func TestClientIP_trustForwardedEmptyFallsBack(t *testing.T) {
	r := &http.Request{
		RemoteAddr: "192.168.1.2:12345",
		Header:     http.Header{"X-Forwarded-For": {" , "}},
	}
	if got := ClientIP(r, true); got != "192.168.1.2" {
		t.Fatalf("got %q", got)
	}
}

func TestClientIP_remoteAddrNoPort(t *testing.T) {
	r := &http.Request{RemoteAddr: "unix"}
	if got := ClientIP(r, false); got != "unix" {
		t.Fatalf("got %q", got)
	}
}
