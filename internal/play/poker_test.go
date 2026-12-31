package play

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/game/poker"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
)

func readPoker(t *testing.T, in *inbox, msgType string) message.PokerState {
	t.Helper()
	raw := in.next(t)
	var msg message.PokerState
	if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != msgType {
		t.Fatalf("message = %s", raw)
	}
	return msg
}

func TestPokerIsPlayedToTheEnd(t *testing.T) {
	ctx := context.Background()
	ann, bob, watcher := createUser(t), createUser(t), createUser(t)
	id := createKind(t, games.Poker, ann, bob)
	in := map[string]*inbox{ann: attachConn(t, ann), bob: attachConn(t, bob)}
	watching := attachConn(t, watcher)
	svc.Watch(ctx, watcher, id)
	readPoker(t, watching, message.TypePokerWatchState)
	loser, moves := "", 0
	for player := loadForPlay(t, id).CurrentPlayerID; loser == ""; {
		if moves++; moves > 5000 {
			t.Fatal("the game does not end")
		}
		g := loadForPlay(t, id)
		command, err := games.All().BotMove(g.Kind, g.position.View(player, svc.table(ctx, g)))
		if err != nil {
			t.Fatal(err)
		}
		svc.Move(ctx, player, command)
		states := map[string]message.PokerState{}
		for _, p := range []string{ann, bob} {
			states[p] = readPoker(t, in[p], message.TypePokerState)
		}
		st := states[ann]
		if watched := readPoker(t, watching, message.TypePokerWatchState); len(watched.Hand) != 0 || watched.Combination != nil || watched.Pot != st.Pot {
			t.Fatalf("the watcher got %+v", watched)
		}
		if player = st.CurrentPlayer; st.Finished {
			if loser = st.Winner; loser == "" || st.FinishReason != message.FinishReasonChips || st.Stacks[loser] != 0 || len(st.LastHands) == 0 {
				t.Fatalf("the last state = %+v", st)
			}
		}
	}
	for _, player := range []string{ann, bob} {
		want := stats{1, 0, 1512}
		if player == loser {
			want = stats{0, 1, 1488}
		}
		if got := loadStatsIn(t, games.Poker, player); got != want {
			t.Errorf("%+v, want %+v", got, want)
		}
	}
	if events := loadEvents(t, id); len(events) != moves+1 { // the start and every move
		t.Errorf("%d events after %d moves", len(events), moves)
	}
}

func TestPokerWithTheBot(t *testing.T) {
	ctx := context.Background()
	s := newBotTestService()
	player := createUser(t)
	createKind(t, games.Poker, player, db.BotID)
	in := attachConn(t, player)
	if !s.Resume(ctx, player) {
		t.Fatal("no game")
	}
	for range 5000 {
		st := readPoker(t, in, message.TypePokerState)
		if st.Finished {
			return
		}
		if st.CurrentPlayer != player {
			continue
		}
		command, err := games.All().BotMove(games.Poker, &st)
		if err != nil {
			t.Fatal(err)
		}
		s.Move(ctx, player, command)
	}
	t.Fatal("the game does not end")
}

func TestPokerRefusalAndTimeout(t *testing.T) {
	ctx := context.Background()
	id := createKind(t, games.Poker, createUser(t), createUser(t))
	g := loadForPlay(t, id)
	player := g.CurrentPlayerID
	in := attachConn(t, player)
	svc.Move(ctx, player, message.Message{"type": message.TypePokerRaise, "amount": 30.0})
	if got := readError(t, in); got != "The smallest bet is 40" {
		t.Errorf("error = %q", got)
	}
	unlock := svc.lockGame(id)
	svc.handleTurnTimeout(ctx, id, g)
	unlock()
	// The small blind is lost, and the other player deals
	st := readPoker(t, in, message.TypePokerState)
	if st.CurrentPlayer == player || st.MissedTurns != 1 || st.Number != 2 || st.Stacks[player]+st.Bets[player] != poker.StartingStack-10 {
		t.Errorf("state = %+v", st)
	}
	var missed message.TurnMissed
	if err := json.Unmarshal(in.next(t), &missed); err != nil || missed.Action != message.MissedActionFold || missed.GameID != id {
		t.Errorf("missed = %+v, %v", missed, err)
	}
}
