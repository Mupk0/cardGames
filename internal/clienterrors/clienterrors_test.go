package clienterrors

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/util"
)

func send(t *testing.T, method, body string) (code int, log string) {
	t.Helper()
	var out bytes.Buffer
	old := util.Logger
	util.Logger = slog.New(slog.NewJSONHandler(&out, nil))
	defer func() { util.Logger = old }()
	r := httptest.NewRequest(method, "/api/client-errors", strings.NewReader(body))
	r.RemoteAddr = "203.0.113.7:1234"
	r.Header.Set("User-Agent", "full-user-agent")
	rec := httptest.NewRecorder()
	Handle(rec, r)
	return rec.Code, out.String()
}

func TestReportIsLogged(t *testing.T) {
	code, log := send(t, "POST", `{"category":"rendering","message":"boom\nfake record","stack":"at f (/a.js:1:2)","browser":"Firefox 140"}`)
	if code != 204 || strings.Count(log, "\n") != 1 {
		t.Fatalf("code = %d, log = %q, want one record", code, log)
	}
	for _, want := range []string{`"category":"rendering"`, `boom`, `/a.js:1:2`, `Firefox 140`} {
		if !strings.Contains(log, want) {
			t.Errorf("no %q in the log: %s", want, log)
		}
	}
	for _, private := range []string{"203.0.113.7", "full-user-agent"} {
		if strings.Contains(log, private) {
			t.Errorf("%q must not be in the log: %s", private, log)
		}
	}
}

func TestReportIsLimited(t *testing.T) {
	code, log := send(t, "POST", `{"category":"made_up","message":"`+strings.Repeat("ж", 2000)+`"}`)
	if code != 204 || !strings.Contains(log, `"category":"unknown"`) || strings.Count(log, "ж") != maxMessage/2 {
		t.Errorf("code = %d, log = %s", code, log)
	}
}

func TestBadReportsAreRefused(t *testing.T) {
	for _, tt := range []struct {
		name, method, body string
		want               int
	}{
		{"method", "GET", "", 405},
		{"not JSON", "POST", "boom", 400},
		{"no message", "POST", `{"category":"unknown","message":" "}`, 400},
		{"too large", "POST", `{"message":"` + strings.Repeat("a", maxBody) + `"}`, 400},
	} {
		if code, log := send(t, tt.method, tt.body); code != tt.want || log != "" {
			t.Errorf("%s: code = %d, log = %q, want %d and no record", tt.name, code, log, tt.want)
		}
	}
}
