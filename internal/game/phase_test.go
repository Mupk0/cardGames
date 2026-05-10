package game

import "testing"

func TestGamePhase_String(t *testing.T) {
	if PhaseAttack.String() != "attack" {
		t.Fatal(PhaseAttack.String())
	}
}

func TestGamePhase_IsValid(t *testing.T) {
	if !PhaseDefend.IsValid() {
		t.Fatal()
	}
	if GamePhase("nope").IsValid() {
		t.Fatal()
	}
}

func TestParseGamePhase(t *testing.T) {
	if ParseGamePhase("defend") != PhaseDefend {
		t.Fatal()
	}
	if ParseGamePhase("unknown") != PhaseAttack {
		t.Fatal("default should be attack")
	}
}
