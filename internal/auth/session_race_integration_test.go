//go:build integration

package auth

import (
	"context"
	"database/sql"
	"net/http"
	"testing"
	"time"
)

// waitForLock waits until n queries of this database wait for a lock.
func waitForLock(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var waiting int
		if err := testAccounts.conn.QueryRow(`SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d queries wait for a lock, want %d", waiting, n)
		}
	}
}

// Every way to end a session, with the credentials prepared before the race.
func sessionEnds(t *testing.T, s session) map[string]func() int {
	reset := requestReset(t, s.UserID)
	return map[string]func() int{
		"login": func() int {
			code, _ := call(testHandlers.Login, toJSON(map[string]string{"username": s.Username, "password": testPassword}))
			return code
		},
		"logout": func() int {
			code, _ := call(testHandlers.Logout, toJSON(map[string]string{"refresh_token": s.RefreshToken}))
			return code
		},
		"password reset": func() int {
			code, _ := call(testHandlers.ResetPassword, toJSON(map[string]string{"token": reset, "password": "another-password"}))
			return code
		},
	}
}

// A refresh that is about to commit when the session ends must not leave a valid token.
func TestSessionEndRevokesTokenOfSimultaneousRefresh(t *testing.T) {
	for _, name := range []string{"login", "logout", "password reset"} {
		t.Run(name, func(t *testing.T) {
			s := register(t)
			end := sessionEnds(t, s)[name]
			code := make(chan int, 1)
			var fresh string
			err := testAccounts.inTx(t.Context(), func(ctx context.Context, tx *sql.Tx) (err error) {
				if _, _, err = lockTokenOwner(ctx, tx, s.RefreshToken); err != nil {
					return err
				}
				if fresh, err = testAccounts.insertRefreshToken(ctx, tx, s.UserID); err != nil {
					return err
				}
				go func() { code <- end() }()
				waitForLock(t, 1)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := <-code; got != http.StatusOK {
				t.Fatalf("%s: %d", name, got)
			}
			if got, _, _ := refresh(t, fresh); got != http.StatusUnauthorized {
				t.Errorf("the token issued during the %s: %d, want 401", name, got)
			}
			if accessError(s.Token) == nil {
				t.Error("the access token still works")
			}
		})
	}
}

// The other order: a refresh or a logout that waits for the end of the session must see that its token is revoked.
func TestWaitingRequestSeesRevokedToken(t *testing.T) {
	s := register(t)
	user, err := testAccounts.GetUserByID(t.Context(), s.UserID)
	if err != nil {
		t.Fatal(err)
	}
	body := toJSON(map[string]string{"refresh_token": s.RefreshToken})
	refreshed, loggedOut := make(chan int, 1), make(chan int, 1)
	_, sid, err := testAccounts.changeSession(t.Context(), func(ctx context.Context, tx *sql.Tx) (string, int64, error) {
		sid, err := nextSession(ctx, tx, `UPDATE users SET auth_session_id = auth_session_id + 1 WHERE id = $1 RETURNING auth_session_id`, s.UserID)
		if err != nil {
			return "", 0, err
		}
		go func() { code, _ := call(testHandlers.Refresh, body); refreshed <- code }()
		go func() { code, _ := call(testHandlers.Logout, body); loggedOut <- code }()
		waitForLock(t, 2)
		return s.UserID, sid, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if code := <-refreshed; code != http.StatusUnauthorized {
		t.Errorf("refresh: %d, want 401", code)
	}
	if code := <-loggedOut; code != http.StatusOK {
		t.Errorf("logout: %d", code)
	}
	if now, err := testAccounts.GetAuthSessionID(t.Context(), user.ID); err != nil || now != sid {
		t.Errorf("the logout with an old token ended the new session: %d, want %d, %v", now, sid, err)
	}
}

// A login that has checked the old password must not sign in after it was changed.
func TestLoginWithPasswordChangedMeanwhile(t *testing.T) {
	s := register(t)
	raw := requestReset(t, s.UserID)
	user, err := testAccounts.AuthenticateUser(t.Context(), s.Username, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if code, msg, _ := resetPassword(t, raw, "another-password"); code != http.StatusOK {
		t.Fatalf("reset: %d %s", code, msg)
	}
	if _, _, err := testAccounts.StartSession(t.Context(), user); err == nil {
		t.Error("signed in with the old password")
	}
}
