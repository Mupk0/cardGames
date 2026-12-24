package ws

import (
	"testing"
	"time"
)

func TestTicketWorksOnce(t *testing.T) {
	id := issueTicket("jwt")
	if token, ok := redeemTicket(id); !ok || token != "jwt" {
		t.Errorf("first use: %q, %v", token, ok)
	}
	if _, ok := redeemTicket(id); ok {
		t.Error("the ticket worked twice")
	}
	if _, ok := redeemTicket("unknown"); ok {
		t.Error("an unknown ticket worked")
	}
}

func TestTicketExpires(t *testing.T) {
	expire := func(id string) {
		tickets.Lock()
		defer tickets.Unlock()
		tickets.byID[id] = ticket{token: "jwt", expiresAt: time.Now().Add(-time.Second)}
	}
	expire("old")
	if _, ok := redeemTicket("old"); ok {
		t.Error("an expired ticket worked")
	}
	expire("forgotten")
	_, _ = redeemTicket(issueTicket("jwt"))
	tickets.Lock()
	defer tickets.Unlock()
	if len(tickets.byID) != 0 {
		t.Errorf("%d tickets left in memory", len(tickets.byID))
	}
}
