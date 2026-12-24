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
	"github.com/Mupk0/cardsGo/internal/db"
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
	deleteToken   = `DELETE FROM refresh_tokens WHERE token_hash`
	bumpSession   = `UPDATE users SET auth_session_id`
)

// mockDB replaces the global connection for one test; at the end all expected queries must have been made.
func mockDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	old := db.Conn
	db.Conn = conn
	t.Cleanup(func() {
		db.Conn = old
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return conn, mock
}

func userRow(id, username, password string) *sqlmock.Rows {
	hash, _ := HashPassword(password)
	return sqlmock.NewRows([]string{"id", "username", "email", "password_hash", "wins", "losses", "rating", "created_at", "updated_at"}).
		AddRow(id, username, nil, hash, 0, 0, 1500, time.Now(), time.Now())
}

func sessionRow(id int64) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"auth_session_id"}).AddRow(id)
}

func TestHandlersReportServerErrors(t *testing.T) {
	const (
		password    = "correct-password"
		credentials = `{"username":"player","password":"` + password + `","use_cookie":true}`
		token       = `{"refresh_token":"raw","use_cookie":true}`
	)
	uid := uuid.NewString()
	created := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"created_at", "updated_at"}).AddRow(time.Now(), time.Now())
	}
	stored := func(expires time.Time) *sqlmock.Rows {
		return sqlmock.NewRows([]string{"user_id", "expires_at"}).AddRow(uid, expires)
	}
	valid := time.Now().Add(time.Hour)
	ok := sqlmock.NewResult(0, 1)

	tests := []struct {
		name   string
		h      http.HandlerFunc
		body   string
		expect func(m sqlmock.Sqlmock)
		want   int
	}{
		{"register: insert", testHandlers.Register, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(insertUser).WillReturnError(errDB)
		}, 500},
		{"register: name is taken", testHandlers.Register, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(insertUser).WillReturnError(&pq.Error{Code: "23505", Constraint: "users_username_key"})
		}, 400},
		{"register: session", testHandlers.Register, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(insertUser).WillReturnRows(created())
			m.ExpectQuery(selectSession).WillReturnError(errDB)
		}, 500},
		{"register: refresh token", testHandlers.Register, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(insertUser).WillReturnRows(created())
			m.ExpectQuery(selectSession).WillReturnRows(sessionRow(1))
			m.ExpectExec(insertRefresh).WillReturnError(errDB)
		}, 500},

		// A database failure must not look like a wrong password.
		{"login: user", testHandlers.Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnError(errDB)
		}, 500},
		{"login: unknown user", testHandlers.Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnError(sql.ErrNoRows)
		}, 401},
		{"login: revoke tokens", testHandlers.Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnRows(userRow(uid, "player", password))
			m.ExpectExec(deleteAll).WillReturnError(errDB)
		}, 500},
		{"login: new session", testHandlers.Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnRows(userRow(uid, "player", password))
			m.ExpectExec(deleteAll).WillReturnResult(ok)
			m.ExpectQuery(bumpSession).WillReturnError(errDB)
		}, 500},
		{"login: refresh token", testHandlers.Login, credentials, func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnRows(userRow(uid, "player", password))
			m.ExpectExec(deleteAll).WillReturnResult(ok)
			m.ExpectQuery(bumpSession).WillReturnRows(sessionRow(2))
			m.ExpectExec(insertRefresh).WillReturnError(errDB)
		}, 500},

		// 401 makes the client sign out, so it is only for tokens that are really invalid.
		{"refresh: begin", testHandlers.Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin().WillReturnError(errDB)
		}, 500},
		{"refresh: lookup", testHandlers.Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(deleteToken).WillReturnError(errDB)
			m.ExpectRollback()
		}, 500},
		{"refresh: unknown token", testHandlers.Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(deleteToken).WillReturnError(sql.ErrNoRows)
			m.ExpectRollback()
		}, 401},
		{"refresh: expired token", testHandlers.Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(deleteToken).WillReturnRows(stored(time.Now().Add(-time.Hour)))
			m.ExpectRollback()
		}, 401},
		{"refresh: new token", testHandlers.Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(deleteToken).WillReturnRows(stored(valid))
			m.ExpectExec(insertRefresh).WillReturnError(errDB)
			m.ExpectRollback() // the old token stays valid
		}, 500},
		{"refresh: commit", testHandlers.Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(deleteToken).WillReturnRows(stored(valid))
			m.ExpectExec(insertRefresh).WillReturnResult(ok)
			m.ExpectCommit().WillReturnError(errDB)
		}, 500},
		{"refresh: user", testHandlers.Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(deleteToken).WillReturnRows(stored(valid))
			m.ExpectExec(insertRefresh).WillReturnResult(ok)
			m.ExpectCommit()
			m.ExpectQuery(selectUser).WillReturnError(errDB)
		}, 500},
		{"refresh: session", testHandlers.Refresh, token, func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectQuery(deleteToken).WillReturnRows(stored(valid))
			m.ExpectExec(insertRefresh).WillReturnResult(ok)
			m.ExpectCommit()
			m.ExpectQuery(selectUser).WillReturnRows(userRow(uid, "player", password))
			m.ExpectQuery(selectSession).WillReturnError(errDB)
		}, 500},

		// The cookie must stay: otherwise the user cannot repeat the logout and the token remains valid.
		{"logout: delete", testHandlers.Logout, token, func(m sqlmock.Sqlmock) {
			m.ExpectExec(deleteToken).WillReturnError(errDB)
		}, 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			InvalidateUserCache(uid)
			_, mock := mockDB(t)
			tt.expect(mock)

			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			tt.h(rec, req)

			var resp JSONResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("response %q: %v", rec.Body, err)
			}
			if rec.Code != tt.want || resp.Status != "error" || resp.Message == "" || resp.Data != nil {
				t.Errorf("%d %s, want %d without data", rec.Code, rec.Body, tt.want)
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
	t.Cleanup(func() { InvalidateUserCache(uid) })
	conn, mock := mockDB(t)
	bcryptCost -= 2
	mock.ExpectQuery(selectUser).WillReturnRows(userRow(uid, uid, "correct-password"))
	bcryptCost += 2
	mock.ExpectExec(`UPDATE users SET password_hash`).WillReturnError(errDB)
	if user, err := AuthenticateUser(t.Context(), conn, uid, "correct-password"); err != nil || user.ID != uid {
		t.Errorf("%+v, %v", user, err)
	}
}

func TestValidateAccessSessionDoesNotCacheErrors(t *testing.T) {
	uid := uuid.NewString()
	conn, mock := mockDB(t)
	mock.ExpectQuery(selectSession).WillReturnError(errDB)
	if err := ValidateAccessSession(t.Context(), conn, uid, 0); !errors.Is(err, errDB) {
		t.Errorf("error = %v", err)
	}
	mock.ExpectQuery(selectSession).WillReturnError(sql.ErrNoRows)
	if ValidateAccessSession(t.Context(), conn, uid, 0) == nil {
		t.Error("the session of an unknown user was accepted")
	}
	mock.ExpectQuery(selectSession).WillReturnRows(sessionRow(3))
	if err := ValidateAccessSession(t.Context(), conn, uid, 3); err != nil {
		t.Error(err)
	}
}

func TestFailedSessionChangeClearsCache(t *testing.T) {
	uid := uuid.NewString()
	conn, mock := mockDB(t)
	getCache().setSession(uid, 1)
	mock.ExpectQuery(bumpSession).WillReturnError(errDB) // the server may have applied it before the failure
	if _, err := BumpAuthSessionID(t.Context(), conn, uid); !errors.Is(err, errDB) {
		t.Errorf("error = %v", err)
	}
	if _, found := getCache().getSession(uid); found {
		t.Error("the session that may be outdated is still cached")
	}
}

func TestGetUserIDFromPlayerID(t *testing.T) {
	const query = `SELECT user_id FROM players`
	playerID := uuid.NewString()
	conn, mock := mockDB(t)
	for _, prepare := range []func(q *sqlmock.ExpectedQuery){
		func(q *sqlmock.ExpectedQuery) { q.WillReturnError(errDB) },
		func(q *sqlmock.ExpectedQuery) { q.WillReturnError(sql.ErrNoRows) },
		func(q *sqlmock.ExpectedQuery) { q.WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(nil)) },
	} {
		prepare(mock.ExpectQuery(query))
		if id, err := GetUserIDFromPlayerIDCached(t.Context(), conn, playerID); err == nil || id != "" {
			t.Errorf("%q, %v, want an error", id, err)
		}
	}
	mock.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow("user"))
	for range 2 { // the second time without a query
		if id, err := GetUserIDFromPlayerIDCached(t.Context(), conn, playerID); err != nil || id != "user" {
			t.Errorf("%q, %v", id, err)
		}
	}
}

func TestApplyMatchResultErrors(t *testing.T) {
	const query, update = `SELECT p.id, u.id, u.rating`, `UPDATE users`
	columns := []string{"player", "user", "rating", "games"}
	for name, expect := range map[string]func(m sqlmock.Sqlmock){
		"query": func(m sqlmock.Sqlmock) { m.ExpectQuery(query).WillReturnError(errDB) },
		"scan": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(query).WillReturnRows(sqlmock.NewRows(columns).AddRow("a", "a", "not a number", 0))
		},
		"rows": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(query).WillReturnRows(sqlmock.NewRows(columns).AddRow("a", "a", 1500, 0).AddRow("b", "b", 1500, 0).RowError(1, errDB))
		},
		"second update": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(query).WillReturnRows(sqlmock.NewRows(columns).AddRow("a", "a", 1500, 0).AddRow("b", "b", 1500, 0))
			m.ExpectExec(update).WillReturnResult(sqlmock.NewResult(0, 1))
			m.ExpectExec(update).WillReturnError(errDB)
		},
	} {
		t.Run(name, func(t *testing.T) {
			conn, mock := mockDB(t)
			mock.ExpectBegin()
			expect(mock)
			mock.ExpectRollback()
			tx, err := conn.Begin()
			if err != nil {
				t.Fatal(err)
			}
			if ids, err := ApplyMatchResultTx(t.Context(), tx, []string{"a", "b"}, "a"); err == nil || ids != nil {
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
	_, mock := mockDB(t)
	mock.ExpectExec(query).WillReturnError(errDB)
	mock.ExpectExec(query).WillReturnResult(sqlmock.NewResult(0, 3))
	cleanupExpiredRefreshTokens(context.Background())
	cleanupExpiredRefreshTokens(context.Background())
}
