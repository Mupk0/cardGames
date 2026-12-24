package auth

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newTestCache(ttl time.Duration) *userCache {
	return &userCache{
		usersByID:       make(map[string]*cachedUserEntry),
		usersByUsername: make(map[string]*cachedUserEntry),
		playerToUserID:  make(map[string]*cachedUserIDEntry),
		sessions:        make(map[string]cachedSessionEntry),
		defaultTTL:      ttl,
		cleanupInterval: time.Millisecond,
		stopCleanup:     make(chan struct{}),
	}
}

func (c *userCache) size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.usersByID) + len(c.usersByUsername) + len(c.playerToUserID) + len(c.sessions)
}

func TestUserIsCachedUntilInvalidated(t *testing.T) {
	uid := uuid.NewString()
	conn, mock := mockDB(t)
	mock.ExpectQuery(selectUser).WillReturnRows(userRow(uid, uid, "password"))
	first, err := GetUserByIDCached(t.Context(), conn, uid)
	if err != nil {
		t.Fatal(err)
	}
	first.Rating = 1 // neither the first caller nor the next ones may change the cached user
	for range 2 {
		user, err := GetUserByIDCached(t.Context(), conn, uid)
		if err != nil || user.Rating != 1500 {
			t.Fatalf("cached user: %+v, %v", user, err)
		}
		user.Rating = 2
	}
	if user, err := GetUserByUsernameCached(t.Context(), conn, uid); err != nil || user.Rating != 1500 {
		t.Errorf("by name: %+v, %v", user, err)
	}

	InvalidateUserCache(uid)
	mock.ExpectQuery(selectUser).WillReturnError(errDB)
	if _, err := GetUserByIDCached(t.Context(), conn, uid); !errors.Is(err, errDB) {
		t.Errorf("error after invalidation = %v", err)
	}
	mock.ExpectQuery(selectUser).WillReturnRows(userRow(uid, uid, "password")) // the error is not cached
	if _, err := GetUserByUsernameCached(t.Context(), conn, uid); err != nil {
		t.Error(err)
	}
	InvalidateUserCache(uid)
}

func TestCachedLookupsRejectWrongConnection(t *testing.T) {
	id := uuid.NewString()
	if _, err := GetUserByIDCached(t.Context(), nil, id); err == nil {
		t.Error("by id: want an error")
	}
	if _, err := GetUserByUsernameCached(t.Context(), nil, id); err == nil {
		t.Error("by name: want an error")
	}
	if _, err := GetUserIDFromPlayerIDCached(t.Context(), nil, id); err == nil {
		t.Error("by player: want an error")
	}
}

func TestExpiredEntriesAreIgnoredAndRemoved(t *testing.T) {
	c := newTestCache(-time.Second)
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
	done := make(chan struct{})
	go func() { c.cleanupExpired(); close(done) }()
	for deadline := time.Now().Add(5 * time.Second); c.size() != 2 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	if n := c.size(); n != 2 {
		t.Errorf("%d entries are left, want the 2 of the valid user", n)
	}
	close(c.stopCleanup)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("the cleanup did not stop")
	}
}

func TestCacheConcurrentUse(t *testing.T) {
	c := newTestCache(time.Hour)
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
