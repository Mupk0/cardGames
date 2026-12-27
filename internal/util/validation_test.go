package util

import (
	"strings"
	"testing"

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
	for _, name := range []string{"user_123", "mary-ann"} { // the client allows the same characters
		if err := ValidateUsername(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"user name", "user.name", "имя-игрока"} {
		if err := ValidateUsername(name); err == nil {
			t.Fatalf("%q was accepted", name)
		}
	}
	if err := ValidateUsername("ab"); err == nil {
		t.Fatal("want error")
	}
	if err := ValidateUsername(""); err == nil {
		t.Fatal("want error")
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
