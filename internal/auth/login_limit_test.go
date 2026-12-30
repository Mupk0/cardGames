package auth

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/util"
)

func TestLoginLimitOfOneAccount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLoginLimiter()
		l.remember("player", "192.0.2.1")
		for i := range loginAttempts {
			if !l.allow(" player ", fmt.Sprintf("198.51.100.%d", i)) {
				t.Fatalf("attempt %d was refused", i+1)
			}
		}
		if l.allow("player", "203.0.113.1") {
			t.Error("a new address does not help to guess further")
		}
		if !l.allow("player", "192.0.2.1") {
			t.Error("the owner is locked out")
		}
		if !l.allow("other", "203.0.113.1") {
			t.Error("another account is limited")
		}
		time.Sleep(loginWindow + time.Second)
		if !l.allow("player", "203.0.113.1") {
			t.Error("the limit does not end")
		}

		time.Sleep(knownAddressTTL)
		for range loginAttempts {
			l.allow("player", "192.0.2.1")
		}
		if l.allow("player", "192.0.2.1") {
			t.Error("the address is known forever")
		}
	})
}

func TestLoginLimiterMemoryIsLimited(t *testing.T) {
	l := newLoginLimiter()
	for i := range maxKnownAddresses + 10 {
		l.remember(fmt.Sprint(i), "192.0.2.1")
	}
	if n := len(l.known); n != maxKnownAddresses {
		t.Errorf("%d addresses are kept", n)
	}
	long := strings.Repeat("x", util.MaxUsernameLength+1)
	for range loginAttempts + 1 {
		if !l.allow(long, "192.0.2.1") {
			t.Error("a name that cannot exist is counted")
		}
	}
}

// The answer must not depend on whether there is such an account.
func TestLoginIsRefusedAboveTheLimit(t *testing.T) {
	a, mock := mockAccounts(t)
	h := NewHandlers(a, testJWT, CookieOptions{})
	try := func(n int) (int, string) {
		return call(func(w http.ResponseWriter, r *http.Request) {
			r.RemoteAddr = fmt.Sprintf("198.51.100.%d:1", n)
			h.Login(w, r)
		}, `{"username":"nobody","password":"password"}`)
	}
	for n := range loginAttempts {
		mock.ExpectQuery(selectUser).WillReturnError(sql.ErrNoRows)
		if status, code := try(n); status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d %s", n+1, status, code)
		}
	}
	if status, code := try(loginAttempts); status != http.StatusTooManyRequests || code != apperr.TooManyLogins {
		t.Errorf("%d %s", status, code)
	}
}
