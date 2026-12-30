package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// The tests in this file check what happens when a query fails. They need no database.

var errDB = errors.New("secret database detail")

const (
	insertUser    = `INSERT INTO users`
	selectSession = `SELECT auth_session_id FROM users`
	insertRefresh = `INSERT INTO refresh_tokens`
	selectUser    = `SELECT id, username, .* FROM users WHERE`
	deleteAll     = `DELETE FROM refresh_tokens WHERE user_id`
	lockOwner     = `(?s)SELECT id, auth_session_id FROM users.*FROM refresh_tokens WHERE token_hash.*FOR NO KEY UPDATE`
	replaceToken  = `UPDATE refresh_tokens SET expires_at = .* WHERE token_hash`
	checkToken    = `SELECT EXISTS .* FROM refresh_tokens`
	bumpSession   = `(?s)UPDATE users SET .*auth_session_id = auth_session_id \+ 1, updated_at = now\(\)\s+WHERE`
	notify        = `SELECT pg_notify`
)

// mockAccounts returns accounts with a mock connection; at the end all expected queries must have been made.
func mockAccounts(t *testing.T) (*Accounts, sqlmock.Sqlmock) {
	t.Helper()
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return NewAccounts(db.New(conn, 0), 0), mock
}

func userRow(id, username, password string) *sqlmock.Rows {
	hash, _ := HashPassword(password)
	return sqlmock.NewRows([]string{"id", "username", "email", "password_hash", "created_at", "updated_at", "is_guest", "ratings"}).
		AddRow(id, username, nil, hash, time.Now(), time.Now(), false, []byte(`{"durak":{"rating":1524,"wins":1,"losses":0}}`))
}

func sessionRow(id int64) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"auth_session_id"}).AddRow(id)
}

func ownerRow(userID string, id int64) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "auth_session_id"}).AddRow(userID, id)
}

func existsRow(exists bool) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"exists"}).AddRow(exists)
}

// expectNextSession expects the queries of nextSession.
func expectNextSession(m sqlmock.Sqlmock, id int64) {
	m.ExpectQuery(bumpSession).WillReturnRows(sessionRow(id))
	m.ExpectExec(deleteAll).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectExec(notify).WillReturnResult(sqlmock.NewResult(0, 1))
}

func TestHandlersReportServerErrors(t *testing.T) {
	const (
		password    = "correct-password"
		credentials = `{"username":"player","email":"player@example.com","password":"` + password + `","use_cookie":true}`
		token       = `{"refresh_token":"raw","use_cookie":true}`
	)
	uid := uuid.NewString()
	created := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"created_at", "updated_at"}).AddRow(time.Now(), time.Now())
	}
	stored := func(expires time.Time) *sqlmock.Rows {
		return sqlmock.NewRows([]string{"expires_at"}).AddRow(expires)
	}
	valid := time.Now().Add(time.Hour)
	ok := sqlmock.NewResult(0, 1)

	tests := []struct {
		name   string
		h      func(*Handlers, http.ResponseWriter, *http.Request)
		body   string
		expect func(m sqlmock.Sqlmock)
		want   int
	}{
		{"register: insert", (*Handlers).Register, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(insertUser).WillReturnError(errDB)
		}, 500},
		{"register: name is taken", (*Handlers).Register, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(insertUser).WillReturnError(&pq.Error{Code: "23505", Constraint: "users_username_key"})
		}, 400},
		{"register: session", (*Handlers).Register, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(insertUser).WillReturnRows(created())
			m.ExpectQuery(selectSession).WillReturnError(errDB)
		}, 500},
		{"register: refresh token", (*Handlers).Register, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(insertUser).WillReturnRows(created())
			m.ExpectQuery(selectSession).WillReturnRows(sessionRow(1))
			m.ExpectExec(insertRefresh).WillReturnError(errDB)
		}, 500},

		// A database failure must not look like a wrong password.
		{"login: user", (*Handlers).Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnError(errDB)
		}, 500},
		{"login: unknown user", (*Handlers).Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnError(sql.ErrNoRows)
		}, 401},
		{"login: new session", (*Handlers).Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnRows(userRow(uid, "player", password))
			m.ExpectBegin()
			m.ExpectQuery(bumpSession).WillReturnError(errDB)
			m.ExpectRollback()
		}, 500},
		{"login: password changed meanwhile", (*Handlers).Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnRows(userRow(uid, "player", password))
			m.ExpectBegin()
			m.ExpectQuery(bumpSession).WillReturnError(sql.ErrNoRows)
			m.ExpectRollback()
		}, 401},
		{"login: revoke tokens", (*Handlers).Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnRows(userRow(uid, "player", password))
			m.ExpectBegin()
			m.ExpectQuery(bumpSession).WillReturnRows(sessionRow(2))
			m.ExpectExec(deleteAll).WillReturnError(errDB)
			m.ExpectRollback()
		}, 500},
		{"login: refresh token", (*Handlers).Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnRows(userRow(uid, "player", password))
			m.ExpectBegin()
			expectNextSession(m, 2)
			m.ExpectExec(insertRefresh).WillReturnError(errDB)
			m.ExpectRollback() // the previous session stays
		}, 500},

		// 401 makes the client sign out, so it is only for tokens that are really invalid.
		{"refresh: begin", (*Handlers).Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin().WillReturnError(errDB)
		}, 500},
		{"refresh: lookup", (*Handlers).Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(lockOwner).WillReturnRows(ownerRow(uid, 1))
			m.ExpectQuery(replaceToken).WillReturnError(errDB)
			m.ExpectRollback()
		}, 500},
		{"refresh: unknown token", (*Handlers).Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(lockOwner).WillReturnError(sql.ErrNoRows)
			m.ExpectRollback()
		}, 401},
		{"refresh: owner", (*Handlers).Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(lockOwner).WillReturnError(errDB)
			m.ExpectRollback()
		}, 500},
		{"refresh: revoked meanwhile", (*Handlers).Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(lockOwner).WillReturnRows(ownerRow(uid, 1))
			m.ExpectQuery(replaceToken).WillReturnError(sql.ErrNoRows)
			m.ExpectRollback()
		}, 401},
		{"refresh: expired token", (*Handlers).Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(lockOwner).WillReturnRows(ownerRow(uid, 1))
			m.ExpectQuery(replaceToken).WillReturnRows(stored(time.Now().Add(-time.Hour)))
			m.ExpectRollback()
		}, 401},
		{"refresh: new token", (*Handlers).Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(lockOwner).WillReturnRows(ownerRow(uid, 1))
			m.ExpectQuery(replaceToken).WillReturnRows(stored(valid))
			m.ExpectExec(insertRefresh).WillReturnError(errDB)
			m.ExpectRollback() // the old token stays valid
		}, 500},
		{"refresh: commit", (*Handlers).Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(lockOwner).WillReturnRows(ownerRow(uid, 1))
			m.ExpectQuery(replaceToken).WillReturnRows(stored(valid))
			m.ExpectExec(insertRefresh).WillReturnResult(ok)
			m.ExpectCommit().WillReturnError(errDB)
		}, 500},
		{"refresh: user", (*Handlers).Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(lockOwner).WillReturnRows(ownerRow(uid, 1))
			m.ExpectQuery(replaceToken).WillReturnRows(stored(valid))
			m.ExpectExec(insertRefresh).WillReturnResult(ok)
			m.ExpectCommit()
			m.ExpectQuery(selectUser).WillReturnError(errDB)
		}, 500},
		// The cookie must stay: otherwise the user cannot repeat the logout and the token remains valid.
		{"logout: delete", (*Handlers).Logout, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(lockOwner).WillReturnRows(ownerRow(uid, 1))
			m.ExpectQuery(checkToken).WillReturnRows(existsRow(true))
			m.ExpectQuery(bumpSession).WillReturnError(errDB)
			m.ExpectRollback()
		}, 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, mock := mockAccounts(t)
			tt.expect(mock)

			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			tt.h(NewHandlers(a, testJWT, CookieOptions{}), rec, req)

			var resp JSONResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("response %q: %v", rec.Body, err)
			}
			if rec.Code != tt.want || resp.Status != "error" || resp.Message == "" || resp.Data != nil {
				t.Errorf("%d %s, want %d without data", rec.Code, rec.Body, tt.want)
			}
			var coded struct{ Code string }
			_ = json.Unmarshal(rec.Body.Bytes(), &coded)
			if coded.Code == "" || (coded.Code == apperr.ServerError) != (rec.Code >= 500) {
				t.Errorf("code %q with status %d", coded.Code, rec.Code)
			}
			if strings.Contains(rec.Body.String(), errDB.Error()) {
				t.Errorf("the reply shows the database error: %s", rec.Body)
			}
			if c := rec.Header().Get("Set-Cookie"); c != "" {
				t.Errorf("a failed request changed the cookie: %s", c)
			}
		})
	}
}

func TestLoginSucceedsWhenHashUpgradeFails(t *testing.T) {
	uid := uuid.NewString()
	a, mock := mockAccounts(t)
	bcryptCost -= 2
	mock.ExpectQuery(selectUser).WillReturnRows(userRow(uid, uid, "correct-password"))
	bcryptCost += 2
	mock.ExpectExec(`UPDATE users SET password_hash`).WillReturnError(errDB)
	if user, err := a.AuthenticateUser(t.Context(), uid, "correct-password"); err != nil || user.ID != uid {
		t.Errorf("%+v, %v", user, err)
	}
}

func TestValidateAccessSessionDoesNotCacheErrors(t *testing.T) {
	uid := uuid.NewString()
	a, mock := mockAccounts(t)
	mock.ExpectQuery(selectSession).WillReturnError(errDB)
	if err := a.ValidateAccessSession(t.Context(), uid, 0); !errors.Is(err, errDB) || errors.Is(err, ErrSessionEnded) {
		t.Errorf("error = %v", err)
	}
	mock.ExpectQuery(selectSession).WillReturnError(sql.ErrNoRows)
	if err := a.ValidateAccessSession(t.Context(), uid, 0); !errors.Is(err, ErrSessionEnded) {
		t.Errorf("the session of an unknown user: %v", err)
	}
	mock.ExpectQuery(selectSession).WillReturnRows(sessionRow(3))
	if err := a.ValidateAccessSession(t.Context(), uid, 3); err != nil {
		t.Error(err)
	}
}

func TestFailedSessionChangeClearsCache(t *testing.T) {
	uid := uuid.NewString()
	a, mock := mockAccounts(t)
	a.cache.setSession(uid, 1)
	mock.ExpectBegin()
	expectNextSession(mock, 2)
	mock.ExpectExec(insertRefresh).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit().WillReturnError(errDB) // the server may have applied it before the failure
	if _, _, err := a.StartSession(t.Context(), &User{ID: uid}); !errors.Is(err, errDB) {
		t.Errorf("error = %v", err)
	}
	if _, found := a.cache.getSession(uid); found {
		t.Error("the session that may be outdated is still cached")
	}
}

func TestGetUserIDFromPlayerID(t *testing.T) {
	const query = `SELECT user_id FROM players`
	playerID := uuid.NewString()
	a, mock := mockAccounts(t)
	for _, prepare := range []func(q *sqlmock.ExpectedQuery){
		func(q *sqlmock.ExpectedQuery) { q.WillReturnError(errDB) },
		func(q *sqlmock.ExpectedQuery) { q.WillReturnError(sql.ErrNoRows) },
		func(q *sqlmock.ExpectedQuery) { q.WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(nil)) },
	} {
		prepare(mock.ExpectQuery(query))
		if id, err := a.GetUserIDFromPlayerIDCached(t.Context(), playerID); err == nil || id != "" {
			t.Errorf("%q, %v, want an error", id, err)
		}
	}
	mock.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow("user"))
	for range 2 { // the second time without a query
		if id, err := a.GetUserIDFromPlayerIDCached(t.Context(), playerID); err != nil || id != "user" {
			t.Errorf("%q, %v", id, err)
		}
	}
}

func TestApplyMatchResultErrors(t *testing.T) {
	const lock, query, wins, history, update = `FOR UPDATE OF u`, `SELECT p.id, p.user_id`, `SELECT count`, `UPDATE game_players`, `INSERT INTO ratings`
	columns := []string{"player", "user", "rating", "wins", "losses"}
	for name, expect := range map[string]func(m sqlmock.Sqlmock){
		"lock":  func(m sqlmock.Sqlmock) { m.ExpectExec(lock).WillReturnError(errDB) },
		"query": func(m sqlmock.Sqlmock) { m.ExpectQuery(query).WillReturnError(errDB) },
		"scan": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(query).WillReturnRows(sqlmock.NewRows(columns).AddRow("a", "a", "not a number", 0, 0))
		},
		"rows": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(query).WillReturnRows(sqlmock.NewRows(columns).AddRow("a", "a", 1500, 0, 0).AddRow("b", "b", 1500, 0, 0).RowError(1, errDB))
		},
		"earlier wins": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(query).WillReturnRows(sqlmock.NewRows(columns).AddRow("a", "a", 1500, 0, 0).AddRow("b", "b", 1500, 0, 0))
			m.ExpectQuery(wins).WillReturnError(errDB)
		},
		"second update": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(query).WillReturnRows(sqlmock.NewRows(columns).AddRow("a", "a", 1500, 0, 0).AddRow("b", "b", 1500, 0, 0))
			m.ExpectQuery(wins).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			m.ExpectExec(history).WillReturnResult(sqlmock.NewResult(0, 1))
			m.ExpectExec(update).WillReturnResult(sqlmock.NewResult(0, 1))
			m.ExpectExec(history).WillReturnResult(sqlmock.NewResult(0, 1))
			m.ExpectExec(update).WillReturnError(errDB)
		},
		"history": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(query).WillReturnRows(sqlmock.NewRows(columns).AddRow("a", "a", 1500, 0, 0).AddRow("b", "b", 1500, 0, 0))
			m.ExpectQuery(wins).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			m.ExpectExec(history).WillReturnError(errDB)
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, mock := mockAccounts(t)
			mock.ExpectBegin()
			if name != "lock" {
				mock.ExpectExec(lock).WillReturnResult(sqlmock.NewResult(0, 2))
			}
			expect(mock)
			mock.ExpectRollback()
			tx, err := a.conn.Begin()
			if err != nil {
				t.Fatal(err)
			}
			if ids, err := ApplyMatchResultTx(t.Context(), tx, "g", "durak", []string{"a", "b"}, "a"); err == nil || ids != nil {
				t.Errorf("%v, %v, want an error", ids, err)
			}
			if err := tx.Rollback(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestRefreshTokenCleanupSurvivesErrors(t *testing.T) {
	const query = `DELETE FROM refresh_tokens WHERE expires_at`
	a, mock := mockAccounts(t)
	mock.ExpectExec(query).WillReturnError(errDB)
	mock.ExpectExec(query).WillReturnResult(sqlmock.NewResult(0, 3))
	a.cleanupExpiredRefreshTokens(context.Background())
	a.cleanupExpiredRefreshTokens(context.Background())
}

func TestSessionNotifications(t *testing.T) {
	a, _ := mockAccounts(t) // no query is allowed
	uid := uuid.NewString()
	a.cache.setSession(uid, 1)
	a.applySessionChange("garbage")
	a.applySessionChange(uid)
	if err := a.ValidateAccessSession(t.Context(), uid, 1); err != nil {
		t.Errorf("a wrong notification ended the session: %v", err)
	}
	a.applySessionChange(uid + " 2")
	if a.ValidateAccessSession(t.Context(), uid, 1) == nil || a.ValidateAccessSession(t.Context(), uid, 2) != nil {
		t.Error("the notification was not applied")
	}
}

func TestLogoutEndsSession(t *testing.T) {
	a, mock := mockAccounts(t)
	uid := uuid.NewString()
	a.cache.setSession(uid, 1)
	mock.ExpectBegin()
	mock.ExpectQuery(lockOwner).WillReturnRows(ownerRow(uid, 1))
	mock.ExpectQuery(checkToken).WillReturnRows(existsRow(true))
	expectNextSession(mock, 2)
	mock.ExpectCommit()
	if got, err := a.EndSession(t.Context(), "raw"); err != nil || got != uid {
		t.Fatalf("%q, %v", got, err)
	}
	if a.ValidateAccessSession(t.Context(), uid, 1) == nil {
		t.Error("access tokens work after the logout")
	}
	mock.ExpectBegin()
	mock.ExpectQuery(lockOwner).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	mock.ExpectBegin()
	mock.ExpectQuery(lockOwner).WillReturnRows(ownerRow(uid, 3))
	mock.ExpectQuery(checkToken).WillReturnRows(existsRow(false)) // a newer login must not be ended
	mock.ExpectRollback()
	for _, token := range []string{"unknown", "revoked meanwhile"} {
		if got, err := a.EndSession(t.Context(), token); err != nil || got != "" {
			t.Errorf("%s token: %q, %v", token, got, err)
		}
	}
}

func TestCookieForAnotherSite(t *testing.T) {
	for _, tt := range []struct {
		options CookieOptions
		want    string
	}{
		{CookieOptions{}, "SameSite=Strict"},
		{CookieOptions{Secure: true, SameSite: http.SameSiteNoneMode}, "HttpOnly; Secure; SameSite=None; Partitioned"},
	} {
		rec := httptest.NewRecorder()
		NewHandlers(nil, nil, tt.options).setRefreshCookie(rec, "v", 60)
		if c := rec.Header().Get("Set-Cookie"); !strings.HasSuffix(c, tt.want) {
			t.Errorf("cookie = %q, want %q", c, tt.want)
		}
	}
}

// Another site can send such a request without CORS permission, and the player would be signed in to a wrong account.
func TestRegisterWithCookieNeedsJSON(t *testing.T) {
	a, _ := mockAccounts(t) // no queries are expected
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(
		`{"username":"alice","email":"alice@example.com","password":"password-1","use_cookie":true}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	NewHandlers(a, testJWT, CookieOptions{}).Register(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType || rec.Header().Get("Set-Cookie") != "" {
		t.Errorf("%d %s, cookie %q", rec.Code, rec.Body, rec.Header().Get("Set-Cookie"))
	}
}
