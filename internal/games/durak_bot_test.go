package games

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Mupk0/cardGames/internal/game/durak"
	"github.com/Mupk0/cardGames/internal/message"
)

func botMove(t *testing.T, p Position, playerID, kind string) message.Message {
	t.Helper()
	command, err := All().BotMove(kind, p.View(playerID, Table{Players: []message.Player{{ID: ann}, {ID: bob}}}))
	if err != nil {
		t.Fatal(err)
	}
	return command
}

func TestDurakBotFinishesItsGames(t *testing.T) {
	const games, maxMoves = 2000, 2000
	for range games {
		p, err := All().New(Durak, []string{ann, bob})
		if err != nil {
			t.Fatal(err)
		}
		moves := 0
		for ; moves < maxMoves; moves++ {
			if _, _, over := p.Result(); over {
				break
			}
			player := p.CurrentPlayer()
			command := botMove(t, p, player, Durak)
			if _, err := p.Move(player, command); err != nil {
				t.Fatalf("%v: %v", command, err)
			}
		}
		if moves == maxMoves {
			t.Fatal("the game does not end")
		}
	}
}

// Whatever the bot may not know must not change its move.
func TestDurakBotDoesNotSeeHiddenCards(t *testing.T) {
	for range 200 {
		st, err := durak.New([]string{ann, bob})
		if err != nil {
			t.Fatal(err)
		}
		st.AttackerID, st.DefenderID = ann, bob
		before := botMove(t, durakPosition{st}, ann, Durak)
		// The opponent gets other cards, and the rest of the deck is in another order. The trump card is seen by all
		hidden := slices.Concat(st.Players[1].Hand, st.Deck[:len(st.Deck)-1])
		slices.Reverse(hidden)
		st.Players[1].Hand = hidden[:6]
		st.Deck = append(slices.Clone(hidden[6:]), st.TrumpCard)
		if after := botMove(t, durakPosition{st}, ann, Durak); !reflect.DeepEqual(before, after) {
			t.Fatalf("%v became %v", before, after)
		}
	}
}

func TestDurakBotChoice(t *testing.T) {
	play := func(card, attackCard string) message.Message {
		m := message.Message{"type": message.TypePlayCard, "card": card}
		if attackCard != "" {
			m["attack_card"] = attackCard
		}
		return m
	}
	pickup, endTurn := message.Message{"type": message.TypePickup}, message.Message{"type": message.TypeEndTurn}
	six := []string{"6C", "7C", "8C", "9C", "10C", "JC"}
	deck := []string{"AS", "2H"}
	tests := []struct {
		name    string
		hand    []string // of ann, hearts are trumps
		table   map[string]string
		pending []string
		deck    []string
		against []string
		defend  bool
		want    message.Message
	}{
		{name: "the lowest card, not a trump", hand: []string{"6H", "KS", "9D"}, deck: deck, against: six, want: play("9D", "")},
		{name: "a second card of the rank", hand: []string{"7S", "7D"}, pending: []string{"7D"}, deck: deck, against: six, want: play("7S", "")},
		{name: "no more cards than the defender has", hand: []string{"7S", "7D"}, pending: []string{"7D"}, against: six[:1], want: endTurn},
		{name: "keeps a trump", hand: []string{"7H", "KS"}, table: map[string]string{"7C": "9C"}, deck: deck, against: six, want: endTurn},
		{name: "throws in the rank of the defence", hand: []string{"9S", "KS"}, table: map[string]string{"7C": "9C"}, deck: deck, against: six, want: play("9S", "")},
		{name: "keeps a king", hand: []string{"KS"}, table: map[string]string{"7C": "KC"}, deck: deck, against: six, want: endTurn},
		{name: "keeps nothing at the end", hand: []string{"KS", "9S"}, table: map[string]string{"7C": "KC"}, against: six, want: play("KS", "")},
		{name: "beats with the cheapest card", defend: true, hand: []string{"6H", "KS", "9S"}, table: map[string]string{"8S": ""}, deck: deck, against: six, want: play("9S", "8S")},
		{name: "beats with a low trump", defend: true, hand: []string{"6H", "AH"}, table: map[string]string{"8S": ""}, deck: deck, against: six, want: play("6H", "8S")},
		{name: "saves an ace of trumps", defend: true, hand: []string{"AH", "9C"}, table: map[string]string{"8S": ""}, deck: deck, against: six, want: pickup},
		{name: "spends it at the end", defend: true, hand: []string{"AH", "9C"}, table: map[string]string{"8S": ""}, against: six, want: play("AH", "8S")},
		{name: "picks up if one card is too strong", defend: true, hand: []string{"9S", "9C"}, table: map[string]string{"8S": "", "8D": ""}, deck: deck, against: six, want: pickup},
		{name: "uses each card once", defend: true, hand: []string{"8S", "10S"}, table: map[string]string{"7S": "", "9S": ""}, deck: deck, against: six, want: play("10S", "9S")},
	}
	for _, tt := range tests {
		st := &durak.State{
			Players:    []durak.Player{{ID: ann, Hand: tt.hand}, {ID: bob, Hand: tt.against}},
			AttackerID: ann, DefenderID: bob, Phase: durak.PhaseAttack, TrumpCard: "2H", Deck: tt.deck, Table: tt.table, Pending: tt.pending,
		}
		if tt.defend {
			st.AttackerID, st.DefenderID, st.Phase = bob, ann, durak.PhaseDefend
		}
		if got := botMove(t, durakPosition{st}, ann, Durak); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
