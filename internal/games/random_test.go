package games

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/game/cards"
	"github.com/Mupk0/cardGames/internal/game/poker"
	"github.com/Mupk0/cardGames/internal/game/uno"
	"github.com/Mupk0/cardGames/internal/message"
)

// TestRandomGames plays games of every kind through the same interface as the server: random commands of
// both players, also ones against the rules, and turns that run out of time. Cards must not be lost or doubled,
// nobody may see what is hidden, every position must survive saving, and every game must end.
//
// The decks are random, so a failure prints the position before the move: with it the move can be repeated.
// "make test-random" plays thousands of them.
func TestRandomGames(t *testing.T) {
	games := 10 // the race detector is slow, and other packages are tested at the same time
	if n, err := strconv.Atoi(os.Getenv("RANDOM_GAMES")); err == nil {
		games = n
	}
	for kind := range All() {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			for range games {
				playRandomGame(t, kind)
			}
		})
	}
}

func playRandomGame(t *testing.T, kind string) {
	t.Helper()
	const maxMoves = 20000
	p, err := All().New(kind, []string{ann, bob})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{} // cards that both players have seen on the table
	if durak, ok := p.(durakPosition); ok {
		seen[durak.st.TrumpCard] = true
	}
	saved := save(t, p)
	for range maxMoves {
		what := randomMove(t, kind, p, saved)
		next := save(t, p)
		restored, err := All().Decode(kind, []byte(next))
		if err != nil {
			t.Fatalf("%s after %s cannot be loaded: %v\nbefore: %s\nafter:  %s", kind, what, err, saved, next)
		}
		if again := save(t, restored); again != next {
			t.Fatalf("%s is saved as\n%s\nand then as\n%s", kind, next, again)
		}
		_, _, over := p.Result()
		if problem := checkCards(p, over); problem != "" {
			t.Fatalf("%s after %s: %s\nbefore: %s\nafter:  %s", kind, what, problem, saved, next)
		}
		if problem := checkViews(t, p, seen); problem != "" {
			t.Fatalf("%s after %s: %s\nbefore: %s\nafter:  %s", kind, what, problem, saved, next)
		}
		if over {
			return
		}
		p, saved = restored, next // as the server does: every action loads the game
	}
	t.Fatalf("%s has not ended in %d moves: %s", kind, maxMoves, saved)
}

func save(t *testing.T, p Position) string {
	t.Helper()
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// randomMove carries out one random command, or lets the time run out, and describes it.
func randomMove(t *testing.T, kind string, p Position, saved string) string {
	t.Helper()
	current := p.CurrentPlayer()
	if current != ann && current != bob {
		t.Fatalf("%s: nobody is to move: %s", kind, saved)
	}
	if rand.IntN(20) > 0 {
		player := current
		if rand.IntN(4) == 0 { // in Durak the attacker may throw cards in; elsewhere it is refused
			player = other(current)
		}
		commands := commandsOf(p, player)
		rand.Shuffle(len(commands), func(i, j int) { commands[i], commands[j] = commands[j], commands[i] })
		if rand.IntN(10) > 0 { // with too many cards drawn for nothing, a game of Uno goes on almost forever
			slices.SortStableFunc(commands, func(x, y message.Message) int { return drawsCard(x) - drawsCard(y) })
		}
		for i, command := range commands {
			if _, err := p.Move(player, command); err == nil {
				return player + "'s " + describe(command)
			}
			if i > 0 { // the first one is random, and one is enough
				continue
			}
			if now := save(t, p); now != saved {
				t.Fatalf("%s: the refused %s of %s has changed\n%s\nto\n%s", kind, describe(command), player, saved, now)
			}
		}
		if player == current {
			t.Fatalf("%s: %s has no legal move: %s", kind, player, saved)
		}
	}
	if _, _, err := p.Timeout(); err != nil {
		t.Fatalf("%s: the time of %s is up: %v in %s", kind, current, err, saved)
	}
	return "the timeout of " + current
}

func describe(command message.Message) string {
	data, _ := json.Marshal(command)
	return string(data)
}

func drawsCard(command message.Message) int {
	if command.Type() == message.TypeUnoDraw || command.Type() == message.TypeUnoPass {
		return 1
	}
	return 0
}

func other(playerID string) string {
	if playerID == ann {
		return bob
	}
	return ann
}

// commandsOf returns the commands that the client could send for this player, legal or not.
func commandsOf(p Position, playerID string) []message.Message {
	var commands []message.Message
	add := func(command message.Message) { commands = append(commands, command) }
	switch view := p.View(playerID, Table{}).(type) {
	case *message.GameState:
		add(message.Message{"type": message.TypeEndTurn})
		add(message.Message{"type": message.TypePickup})
		for _, card := range view.Hand {
			add(message.Message{"type": message.TypePlayCard, "card": card})
			add(message.Message{"type": message.TypeUnselectCard, "card": card})
			for attack := range view.TableCards {
				add(message.Message{"type": message.TypePlayCard, "card": card, "attack_card": attack})
				add(message.Message{"type": message.TypeSelectDefence, "card": card, "attack_card": attack})
			}
		}
	case *message.TwentyOneState:
		add(message.Message{"type": message.TypeTakeCard})
		add(message.Message{"type": message.TypeStand})
	case *message.UnoState:
		add(message.Message{"type": message.TypeUnoDraw})
		add(message.Message{"type": message.TypeUnoPass})
		for _, card := range view.Hand {
			color := string(uno.Colors[rand.IntN(len(uno.Colors))])
			add(message.Message{"type": message.TypeUnoPlay, "card": card, "color": color})
		}
	case *message.PokerState:
		add(message.Message{"type": message.TypePokerFold})
		add(message.Message{"type": message.TypePokerCheck})
		add(message.Message{"type": message.TypePokerCall})
		amount := view.RaiseMin - 5 + rand.IntN(view.RaiseMax-view.RaiseMin+10) // also a little less and more than allowed
		add(message.Message{"type": message.TypePokerRaise, "amount": amount})
	}
	return commands
}

// The full decks in order
var (
	deck36  = slices.Sorted(slices.Values(cards.NewDeck("6", "7", "8", "9", "10", "J", "Q", "K", "A")))
	deckUno = slices.Sorted(slices.Values(uno.NewDeck()))
)

// checkCards returns what is wrong if some card is missing or is in two places.
func checkCards(p Position, over bool) string {
	var all, want []string
	switch p := p.(type) {
	case durakPosition:
		all, want = slices.Concat(p.st.Deck, p.st.Discarded), deck36
		for attack, defence := range p.st.Table {
			all = append(all, attack)
			if defence != "" {
				all = append(all, defence)
			}
		}
	case twentyOnePosition:
		if over {
			return "" // the cards of the last deal are not dealt again
		}
		all, want = slices.Clone(p.st.Deck), deck36
	case unoPosition:
		all, want = slices.Concat(p.st.Deck, p.st.Played), deckUno
	case pokerPosition: // only the cards of this hand are kept, and Decode has checked that they are different
		chips := p.st.Pot
		for _, player := range p.st.Players {
			chips += player.Stack + player.Bet
		}
		if chips != 2*poker.StartingStack {
			return fmt.Sprintf("there are %d chips", chips)
		}
		return ""
	}
	all = append(append(all, handOf(p, ann)...), handOf(p, bob)...)
	slices.Sort(all)
	if !slices.Equal(all, want) {
		return "the cards are not a full deck: " + strings.Join(all, " ")
	}
	return ""
}

func handOf(p Position, playerID string) []string {
	switch view := p.View(playerID, Table{}).(type) {
	case *message.GameState:
		return view.Hand
	case *message.TwentyOneState:
		return view.Hand
	case *message.UnoState:
		return view.Hand
	case *message.PokerState:
		return view.Hand
	}
	return nil
}

// checkViews returns what is wrong if the order of the table does not have its cards, or if the opponent or a watcher is sent a card from a hand that has never been on
// the table. It adds the open cards of this position to seen.
func checkViews(t *testing.T, p Position, seen map[string]bool) string {
	t.Helper()
	for _, owner := range []string{ann, bob} {
		for _, viewer := range []string{other(owner), ""} {
			view := p.View(viewer, Table{})
			public := []string{}
			switch view := view.(type) {
			case *message.TwentyOneState:
				view.LastDeal = nil // it is over, and its cards are dealt again
			case *message.PokerState:
				view.LastHands = nil // the same; TestPokerHidesSecrets checks them
			case *message.UnoState:
				public = append(public, view.TopCard) // there are two of most cards
			}
			if viewer != "" {
				public = append(public, handOf(p, viewer)...)
			}
			data, err := json.Marshal(view)
			if err != nil {
				t.Fatal(err)
			}
			for _, card := range handOf(p, owner) {
				if !seen[card] && !slices.Contains(public, card) && strings.Contains(string(data), `"`+card+`"`) {
					return "viewer \"" + viewer + "\" sees " + card + " of " + owner + ": " + string(data)
				}
			}
		}
	}
	if view, ok := p.View("", Table{}).(*message.GameState); ok {
		if inOrder := slices.Sorted(slices.Values(view.TableOrder)); len(view.TableCards) > 0 && !slices.Equal(inOrder, slices.Sorted(maps.Keys(view.TableCards))) {
			return fmt.Sprintf("the order %v does not have the cards of the table %v", view.TableOrder, view.TableCards)
		}
	}
	if durak, ok := p.(durakPosition); ok { // elsewhere cards do not come back from the table to a hand as they are
		for attack, defence := range durak.st.Table {
			seen[attack], seen[defence] = true, true
		}
	}
	return ""
}
