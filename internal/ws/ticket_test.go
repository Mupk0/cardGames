package ws

import (
	"testing"
	"time"
)

func TestTicketWorksOnce(t *testing.T) {
	tickets := newTicketStore()
	id := tickets.issue("jwt")
	if token, ok := tickets.redeem(id); !ok || token != "jwt" {
		t.Errorf("first use: %q, %v", token, ok)
	}
	if _, ok := tickets.redeem(id); ok {
		t.Error("the ticket worked twice")
	}
	if _, ok := tickets.redeem("unknown"); ok {
		t.Error("an unknown ticket worked")
	}
}

func TestTicketExpires(t *testing.T) {
	tickets := newTicketStore()
	expire := func(id string) {
		tickets.mu.Lock()
		defer tickets.mu.Unlock()
		tickets.byID[id] = ticket{token: "jwt", expiresAt: time.Now().Add(-time.Second)}
	}
	expire("old")
	if _, ok := tickets.redeem("old"); ok {
		t.Error("an expired ticket worked")
	}
	expire("forgotten")
	_, _ = tickets.redeem(tickets.issue("jwt"))
	tickets.mu.Lock()
	defer tickets.mu.Unlock()
	if len(tickets.byID) != 0 {
		t.Errorf("%d tickets left in memory", len(tickets.byID))
	}
}
