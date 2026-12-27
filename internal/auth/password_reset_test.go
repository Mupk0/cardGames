package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/mail"
	"github.com/Mupk0/cardsGo/internal/tasks"
	"github.com/google/uuid"
)

const insertReset = `INSERT INTO password_resets`

// outbox keeps letters instead of sending them.
type outbox struct {
	letters chan mail.Message
	err     error
}

func (o *outbox) Send(_ context.Context, m mail.Message) error {
	o.letters <- m
	return o.err
}

// enableReset returns the letters that h sends and a function that waits for the current ones.
func enableReset(h *Handlers) (*outbox, func()) {
	box, group := &outbox{letters: make(chan mail.Message, 100)}, tasks.NewGroup(context.Background())
	h.EnablePasswordReset(box, "https://game.example.com", group)
	return box, func() { <-group.Close() }
}

func call(h http.HandlerFunc, body string) (int, string) {
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	var resp struct{ Code string }
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return rec.Code, resp.Code
}

func TestForgotPasswordSendsLink(t *testing.T) {
	for locale, subject := range map[string]string{"ru": "Новый пароль", "en": "New password", "xx": "New password"} {
		a, mock := mockAccounts(t)
		h := NewHandlers(a, testJWT, CookieOptions{})
		box, wait := enableReset(h)
		mock.ExpectQuery(selectUser).WithArgs("player@example.com").WillReturnRows(userRow(uuid.NewString(), "player", "x"))
		mock.ExpectExec(insertReset).WillReturnResult(sqlmock.NewResult(0, 1))
		if code, _ := call(h.ForgotPassword, `{"email":" Player@Example.com ","locale":"`+locale+`"}`); code != http.StatusOK {
			t.Fatalf("code = %d", code)
		}
		wait()
		m := <-box.letters
		if m.To != "player@example.com" || !strings.HasPrefix(m.Subject, subject) || !strings.Contains(m.Body, "player") ||
			!regexp.MustCompile(`(?m)^https://game\.example\.com/#reset=[A-Z2-7]{52}$`).MatchString(m.Body) {
			t.Errorf("%s: %+v", locale, m)
		}
	}
}

// The answer must not reveal whether there is an account, or that something went wrong with it.
func TestForgotPasswordAnswerIsTheSame(t *testing.T) {
	for name, expect := range map[string]func(sqlmock.Sqlmock){
		"unknown": func(m sqlmock.Sqlmock) { m.ExpectQuery(selectUser).WillReturnError(sql.ErrNoRows) },
		"select":  func(m sqlmock.Sqlmock) { m.ExpectQuery(selectUser).WillReturnError(errDB) },
		"insert": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(selectUser).WillReturnRows(userRow("u", "player", "x"))
			m.ExpectExec(insertReset).WillReturnError(errDB)
		},
	} {
		a, mock := mockAccounts(t)
		h := NewHandlers(a, testJWT, CookieOptions{})
		box, wait := enableReset(h)
		expect(mock)
		if code, _ := call(h.ForgotPassword, `{"email":"player@example.com"}`); code != http.StatusOK {
			t.Errorf("%s: code = %d", name, code)
		}
		wait()
		if len(box.letters) != 0 {
			t.Errorf("%s: a letter was sent", name)
		}
	}
}

func TestForgotPasswordLimitsLettersToOneAddress(t *testing.T) {
	a, mock := mockAccounts(t)
	mock.MatchExpectationsInOrder(false)
	h := NewHandlers(a, testJWT, CookieOptions{})
	box, wait := enableReset(h)
	box.err = errors.New("the mail server is down") // only the log knows
	for range passwordResetLetters {
		mock.ExpectQuery(selectUser).WillReturnRows(userRow("u", "player", "x"))
		mock.ExpectExec(insertReset).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	for range passwordResetLetters + 2 {
		if code, _ := call(h.ForgotPassword, `{"email":"player@example.com"}`); code != http.StatusOK {
			t.Errorf("code = %d", code)
		}
	}
	wait()
	if n := len(box.letters); n != passwordResetLetters {
		t.Errorf("%d letters, want %d", n, passwordResetLetters)
	}
}

func TestPasswordResetErrors(t *testing.T) {
	const reset = `(?s)DELETE FROM password_resets.*DELETE FROM refresh_tokens.*UPDATE users SET password_hash.*pg_notify`
	valid := `{"token":"raw","password":"new-password"}`
	for _, tt := range []struct {
		name, body string
		h          func(*Handlers, http.ResponseWriter, *http.Request)
		err        error // of the query, if there is one
		status     int
		code       string
	}{
		{"forgot: not JSON", `{`, (*Handlers).ForgotPassword, nil, 400, apperr.InvalidRequest},
		{"forgot: no email", `{}`, (*Handlers).ForgotPassword, nil, 400, apperr.EmailRequired},
		{"forgot: wrong email", `{"email":"a@b"}`, (*Handlers).ForgotPassword, nil, 400, apperr.EmailInvalid},
		{"forgot: no mail server", `{"email":"a@example.com"}`, (*Handlers).ForgotPassword, nil, 503, apperr.EmailUnavailable},
		{"reset: not JSON", `{`, (*Handlers).ResetPassword, nil, 400, apperr.InvalidRequest},
		{"reset: short password", `{"token":"raw","password":"123"}`, (*Handlers).ResetPassword, nil, 400, apperr.PasswordTooShort},
		{"reset: used link", valid, (*Handlers).ResetPassword, sql.ErrNoRows, 400, apperr.ResetLinkInvalid},
		{"reset: database", valid, (*Handlers).ResetPassword, errDB, 500, apperr.ServerError},
	} {
		a, mock := mockAccounts(t)
		if tt.err != nil {
			mock.ExpectQuery(reset).WillReturnError(tt.err)
		}
		h := NewHandlers(a, testJWT, CookieOptions{})
		status, code := call(func(w http.ResponseWriter, r *http.Request) { tt.h(h, w, r) }, tt.body)
		if status != tt.status || code != tt.code {
			t.Errorf("%s: %d %s, want %d %s", tt.name, status, code, tt.status, tt.code)
		}
	}
}
