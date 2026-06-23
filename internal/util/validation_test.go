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
	if err := ValidateUsername("user_123"); err != nil {
		t.Fatal(err)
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
