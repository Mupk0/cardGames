package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestFromHidesInternalErrors(t *testing.T) {
	taken := New(EmailTaken, "taken")
	if got := From(fmt.Errorf("create user: %w", taken)); got != taken {
		t.Errorf("From = %+v, want the wrapped error", got)
	}
	got := From(errors.New("pq: connection to 10.0.0.5 refused"))
	if got.Code != ServerError || strings.Contains(got.Message, "10.0.0.5") {
		t.Errorf("From = %+v, want an error without details", got)
	}
}

func TestWrite(t *testing.T) {
	rec := httptest.NewRecorder()
	Write(rec, 400, With(PasswordTooShort, Params{"min": 8}, "too short"))
	want := `{"status":"error","code":"password_too_short","message":"too short","params":{"min":8}}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 400 || got != want {
		t.Errorf("response = %d %s, want %s", rec.Code, got, want)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
}

// Every code must have a text in both languages of the web client, with the parameters named in codes.go.
func TestCodesAreTranslated(t *testing.T) {
	source, err := os.ReadFile("codes.go")
	if err != nil {
		t.Fatal(err)
	}
	params := map[string][]string{}
	for _, m := range regexp.MustCompile(`(?m)= "([a-z_]+)"(?: +// (.+))?$`).FindAllStringSubmatch(string(source), -1) {
		params["serverError."+m[1]] = nil
		if m[2] != "" {
			params["serverError."+m[1]] = strings.Split(m[2], ", ")
		}
	}
	if len(params) < 30 {
		t.Fatalf("only %d codes found in codes.go", len(params))
	}
	placeholder := regexp.MustCompile(`\{\{(\w+)\}\}`)
	for _, locale := range []string{"en", "ru"} {
		raw, err := os.ReadFile("../../web/src/locales/" + locale + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatal(err)
		}
		for key, want := range params {
			var got []string
			for _, m := range placeholder.FindAllStringSubmatch(texts[key], -1) {
				got = append(got, m[1])
			}
			slices.Sort(got)
			slices.Sort(want)
			if texts[key] == "" || !slices.Equal(got, want) {
				t.Errorf("%s: %s = %q, want a text with parameters %v", locale, key, texts[key], want)
			}
		}
		for key := range texts {
			if _, known := params[key]; !known && strings.HasPrefix(key, "serverError.") {
				t.Errorf("%s: %s does not match any code", locale, key)
			}
		}
	}
}

func TestWriteAuth(t *testing.T) {
	for _, tt := range []struct {
		err    error
		status int
		code   string
	}{
		{errors.New("wrong signature"), 401, SessionExpired},
		{New(AccountNotFound, "no user"), 401, SessionExpired},
		{New(AccountRequired, "a guest"), 403, AccountRequired},
		{fmt.Errorf("check: %w", New(ServerError, "no database")), 503, ServerError},
	} {
		rec := httptest.NewRecorder()
		WriteAuth(rec, tt.err)
		if rec.Code != tt.status || !strings.Contains(rec.Body.String(), `"code":"`+tt.code+`"`) {
			t.Errorf("%v: %d %s", tt.err, rec.Code, rec.Body)
		}
	}
}
