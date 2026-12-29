package durak

import "testing"

func TestGamePhase_IsValid(t *testing.T) {
	for phase, want := range map[GamePhase]bool{
		PhaseAttack: true, PhaseDefend: true, PhasePickup: true, PhaseFinished: true, "": false, "nope": false,
	} {
		if got := phase.IsValid(); got != want {
			t.Errorf("%q: %v, want %v", phase, got, want)
		}
	}
}
