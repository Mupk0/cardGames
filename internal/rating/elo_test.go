package rating

import "testing"

func TestExpectedScore_symmetric(t *testing.T) {
	e := ExpectedScore(1500, 1500)
	if e < 0.499 || e > 0.501 {
		t.Fatalf("expected ~0.5, got %v", e)
	}
}

func TestDeltasAfterMatch_equalRatings(t *testing.T) {
	dw, dl := DeltasAfterMatch(1500, 1500, 100, 100)
	if dw != 16 || dl != -16 {
		t.Fatalf("symmetric K=32: want +16/-16, got %d %d", dw, dl)
	}
}

func TestDeltasAfterMatch_underdogWins(t *testing.T) {
	dw, dl := DeltasAfterMatch(1300, 1700, 100, 100)
	if dw <= 16 {
		t.Fatalf("upset win should gain more than even match; got winner delta %d", dw)
	}
	if dl >= -16 {
		t.Fatalf("stronger player losing should drop more than even match; got loser delta %d", dl)
	}
}

func TestKForPlayer_provisional(t *testing.T) {
	if KForPlayer(0) != KProvisional {
		t.Fatal()
	}
	if KForPlayer(19) != KProvisional {
		t.Fatal()
	}
	if KForPlayer(20) != KMain {
		t.Fatal()
	}
}
