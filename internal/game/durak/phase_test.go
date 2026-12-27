package durak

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
