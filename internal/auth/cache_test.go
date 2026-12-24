package auth

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
)

func (c *userCache) size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.usersByID) + len(c.usersByUsername) + len(c.playerToUserID) + len(c.sessions)
}

func TestUserIsCachedUntilInvalidated(t *testing.T) {
	uid := uuid.NewString()
	a, mock := mockAccounts(t)
	mock.ExpectQuery(selectUser).WillReturnRows(userRow(uid, uid, "password"))
	first, err := a.GetUserByIDCached(t.Context(), uid)
	if err != nil {
		t.Fatal(err)
	}
	first.Rating = 1 // neither the first caller nor the next ones may change the cached user
	for range 2 {
		user, err := a.GetUserByIDCached(t.Context(), uid)
		if err != nil || user.Rating != 1500 {
			t.Fatalf("cached user: %+v, %v", user, err)
		}
		user.Rating = 2
	}
	if user, err := a.GetUserByUsernameCached(t.Context(), uid); err != nil || user.Rating != 1500 {
		t.Errorf("by name: %+v, %v", user, err)
	}

	a.InvalidateUserCache(uid)
	mock.ExpectQuery(selectUser).WillReturnError(errDB)
	if _, err := a.GetUserByIDCached(t.Context(), uid); !errors.Is(err, errDB) {
		t.Errorf("error after invalidation = %v", err)
	}
	mock.ExpectQuery(selectUser).WillReturnRows(userRow(uid, uid, "password")) // the error is not cached
	if _, err := a.GetUserByUsernameCached(t.Context(), uid); err != nil {
		t.Error(err)
	}
}

func TestExpiredEntriesAreIgnoredAndRemoved(t *testing.T) {
	c := newUserCache(-time.Second)
	c.setUserInCache(&User{ID: "u", Username: "name"})
	c.setPlayerToUserIDInCache("p", "u")
	c.sessions["u"] = cachedSessionEntry{sessionID: 1, expiresAt: time.Now().Add(-time.Second)}

	_, byID := c.getUserByIDFromCache("u")
	_, byName := c.getUserByUsernameFromCache("name")
	_, byPlayer := c.getUserIDFromPlayerIDCache("p")
	_, session := c.getSession("u")
	if byID || byName || byPlayer || session {
		t.Errorf("expired entries were used: %v %v %v %v", byID, byName, byPlayer, session)
	}

	c.defaultTTL = time.Hour
	c.setUserInCache(&User{ID: "valid", Username: "valid"})
	c.cleanupExpiredEntries()
	if n := c.size(); n != 2 {
		t.Errorf("%d entries are left, want the 2 of the valid user", n)
	}
}

func TestPeriodicCleanupStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		n := 0
		go every(ctx, time.Minute, func() { n++ })
		time.Sleep(150 * time.Second)
		stop()
		synctest.Wait() // a leaked goroutine would fail the test
		if n != 2 {
			t.Errorf("ran %d times, want 2", n)
		}
	})
}

func TestCacheConcurrentUse(t *testing.T) {
	c := newUserCache(time.Hour)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for n := range 200 {
				c.setUserInCache(&User{ID: "u", Username: "name"})
				c.getUserByUsernameFromCache("name")
				c.setSession("u", int64(i*200+n))
				c.getSession("u")
				c.removeUserFromCache("u")
				c.cleanupExpiredEntries()
			}
		})
	}
	wg.Wait()
	if id, _ := c.getSession("u"); id != 7*200+199 {
		t.Errorf("session = %d, want the newest", id)
	}
}
