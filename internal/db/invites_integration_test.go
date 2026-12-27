//go:build integration

package db

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestInvites(t *testing.T) {
	ctx := t.Context()
	var users []string
	for range 2 {
		id := uuid.NewString()
		if _, err := testDB.conn.Exec(`INSERT INTO users (id, username, password_hash) VALUES ($1, $2, 'x')`, id, "inv_"+id[:8]); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = testDB.conn.Exec(`DELETE FROM users WHERE id = $1`, id) })
		users = append(users, id)
	}
	stored := func() []Invite {
		t.Helper()
		all, err := testDB.ListInvites(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(all, func(in Invite) bool { return in.HostID != users[0] })
	}
	save := func(in Invite) {
		t.Helper()
		if err := testDB.SaveInvite(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	in := Invite{Code: uuid.NewString(), HostID: users[0], Kind: "durak", ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Millisecond)}
	for _, in.GuestID = range []string{"", users[1], ""} {
		save(in)
		if got := stored(); len(got) != 1 || got[0].Code != in.Code || got[0].GuestID != in.GuestID || got[0].Kind != in.Kind || !got[0].ExpiresAt.Equal(in.ExpiresAt) {
			t.Errorf("invites = %+v, want %+v", got, in)
		}
	}
	in.Code, in.Kind = uuid.NewString(), "other"
	save(in)
	if got := stored(); len(got) != 1 || got[0].Code != in.Code || got[0].Kind != in.Kind {
		t.Errorf("a new invite has not replaced the old one: %+v", got)
	}
	if err := testDB.DeleteInvite(ctx, in.Code); err != nil || len(stored()) != 0 {
		t.Errorf("left %+v, %v", stored(), err)
	}
	in.ExpiresAt = time.Now().Add(-time.Minute)
	save(in)
	if got := stored(); len(got) != 0 {
		t.Errorf("expired: %+v", got)
	}
}
