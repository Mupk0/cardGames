package util

import (
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/apperr"

	"github.com/google/uuid"
)

func TestValidateCard(t *testing.T) {
	if err := ValidateCard("AS"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateCard("10H"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateCard(""); err == nil {
		t.Fatal("want error")
	}
	if err := ValidateCard("1S"); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateCards(t *testing.T) {
	if err := ValidateCards([]string{"AS", "KD"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateCards([]string{"AS", "bad"}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidatePlayerID(t *testing.T) {
	id := uuid.New().String()
	if err := ValidatePlayerID(id); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePlayerID(""); err == nil {
		t.Fatal("want error")
	}
	if err := ValidatePlayerID("not-a-uuid"); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateOptionalPlayerID(t *testing.T) {
	if err := ValidateOptionalPlayerID(""); err != nil {
		t.Fatal(err)
	}
	if err := ValidateOptionalPlayerID("x"); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateGameID(t *testing.T) {
	if err := ValidateGameID("ab-12_CD"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateGameID(""); err == nil {
		t.Fatal("want error")
	}
	if err := ValidateGameID("bad id"); err == nil {
		t.Fatal("want error")
	}
	if err := ValidateGameID(strings.Repeat("a", MaxGameIDLength+1)); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateUsername(t *testing.T) {
	for _, name := range []string{"user_123", "mary-ann", strings.Repeat("a", MinUsernameLength), strings.Repeat("a", 20)} { // the client allows the same characters
		if err := ValidateUsername(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"user name", "user.name", "имя-игрока"} {
		if err := ValidateUsername(name); err == nil {
			t.Fatalf("%q was accepted", name)
		}
	}
	for name, code := range map[string]string{
		"": apperr.UsernameRequired, "ab": apperr.UsernameTooShort, strings.Repeat("a", 21): apperr.UsernameTooLong,
	} {
		if err := ValidateUsername(name); apperr.From(err).Code != code {
			t.Errorf("%q: %v, want %s", name, err, code)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("secret12"); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePassword("short"); err == nil {
		t.Fatal("want error for too-short password")
	}
	tooLong := string(make([]byte, MaxPasswordLength+1))
	if err := ValidatePassword(tooLong); err == nil {
		t.Fatal("want error for too-long password")
	}
}

func TestValidateEmail(t *testing.T) {
	for _, email := range []string{"a@example.com", "first.last+tag@mail.example.co.uk", "a@xn--80ak6aa92e.com"} {
		if err := ValidateEmail(email); err != nil {
			t.Errorf("%q: %v", email, err)
		}
	}
	for _, email := range []string{"", "a", "a@", "@example.com", "a@example", "a b@example.com", "a@example.com\r\nBcc: b@example.com",
		"a@-example.com", "Bob <a@example.com>", "a@example.com,b@example.com", strings.Repeat("a", 250) + "@example.com"} {
		if ValidateEmail(email) == nil {
			t.Errorf("%q was accepted", email)
		}
	}
	if got := NormalizeEmail(" User@Example.COM\t"); got != "user@example.com" {
		t.Errorf("normalized = %q", got)
	}
}

func TestGuestNames(t *testing.T) {
	for name, want := range map[string]bool{
		"guest-48213": true, "GUEST-1": true, "guest-": false, "guest-star": false, "my-guest-1": false, "guest_1": false,
	} {
		if IsGuestName(name) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
}
