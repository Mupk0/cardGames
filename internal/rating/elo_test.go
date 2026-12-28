package rating

import "testing"

func TestExpectedScore_symmetric(t *testing.T) {
	e := ExpectedScore(1500, 1500)
	if e < 0.499 || e > 0.501 {
		t.Fatalf("expected ~0.5, got %v", e)
	}
}

func TestDeltasAfterMatch_equalRatings(t *testing.T) {
	dw, dl := DeltasAfterMatch("durak", Stats{1500, 50, 50}, Stats{1500, 50, 50}, 0)
	if dw != 16 || dl != -16 {
		t.Fatalf("symmetric K=32: want +16/-16, got %d %d", dw, dl)
	}
}

func TestDeltasAfterMatch_underdogWins(t *testing.T) {
	dw, dl := DeltasAfterMatch("durak", Stats{1300, 50, 50}, Stats{1700, 50, 50}, 0)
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

func TestDeltasAfterMatch_repeatedWins(t *testing.T) {
	total := 0
	for wins, want := range []int{24, 12, 6, 3, 2, 1, 0, 0} {
		dw, dl := DeltasAfterMatch("durak", Stats{Rating: 1500}, Stats{Rating: 1500}, wins)
		if dw != want || dl != -want {
			t.Errorf("after %d wins: %+d/%+d, want %+d/%+d", wins, dw, dl, want, -want)
		}
		total += dw
	}
	if total > 48 {
		t.Errorf("all the wins brought %d, more than two first ones", total)
	}
}

func TestDeltasAfterMatch_luck(t *testing.T) {
	for games, want := range map[int]int{0: 12, 100: 8} {
		player := Stats{Rating: 1500, Wins: games}
		if dw, dl := DeltasAfterMatch("twenty_one", player, player, 0); dw != want || dl != -want {
			t.Errorf("after %d games: %+d/%+d, want half of the change in Durak, %d", games, dw, dl, want)
		}
	}
}
