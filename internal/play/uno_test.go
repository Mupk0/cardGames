package play

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
)

func readUno(t *testing.T, in *inbox, msgType string) message.UnoState {
	t.Helper()
	raw := in.next(t)
	var msg message.UnoState
	if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != msgType {
		t.Fatalf("message = %s", raw)
	}
	return msg
}

func TestUnoIsPlayedToTheEnd(t *testing.T) {
	ctx := context.Background()
	ann, bob, watcher := createUser(t), createUser(t), createUser(t)
	id := createKind(t, games.Uno, ann, bob)
	in := map[string]*inbox{ann: attachConn(t, ann), bob: attachConn(t, bob)}
	watching := attachConn(t, watcher)
	svc.Watch(ctx, watcher, id)
	readUno(t, watching, message.TypeUnoWatchState)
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
		states := map[string]message.UnoState{}
		for _, p := range []string{ann, bob} {
			states[p] = readUno(t, in[p], message.TypeUnoState)
			if st := states[p]; st.DrawnCard != "" && st.CurrentPlayer != p {
				t.Fatalf("the card drawn by the opponent is seen: %+v", st)
			}
		}
		if st := readUno(t, watching, message.TypeUnoWatchState); len(st.Hand) != 0 || st.DrawnCard != "" || st.TopCard != states[ann].TopCard {
			t.Fatalf("the watcher got %+v", st)
		}
		st := states[ann]
		player = st.CurrentPlayer
		if st.Finished {
			if loser = st.Winner; loser == "" || st.FinishReason != message.FinishReasonCards || len(states[loser].Hand) == 0 {
				t.Fatalf("the last state = %+v", states)
			}
		}
	}
	for _, player := range []string{ann, bob} {
		want := stats{1, 0, 1512}
		if player == loser {
			want = stats{0, 1, 1488}
		}
		if got := loadStatsIn(t, games.Uno, player); got != want {
			t.Errorf("%+v, want %+v", got, want)
		}
	}
	if events := loadEvents(t, id); len(events) != moves+1 { // the start and every move
		t.Errorf("%d events after %d moves", len(events), moves)
	}
}

func TestUnoWithTheBot(t *testing.T) {
	ctx := context.Background()
	s := newBotTestService()
	player := createUser(t)
	createKind(t, games.Uno, player, db.BotID)
	in := attachConn(t, player)
	if !s.Resume(ctx, player) {
		t.Fatal("no game")
	}
	for range 5000 {
		st := readUno(t, in, message.TypeUnoState)
		if st.Finished {
			return
		}
		if st.CurrentPlayer != player {
			continue
		}
		command, err := games.All().BotMove(games.Uno, &st)
		if err != nil {
			t.Fatal(err)
		}
		s.Move(ctx, player, command)
	}
	t.Fatal("the game does not end")
}

func TestUnoTimeout(t *testing.T) {
	ctx := context.Background()
	id := createKind(t, games.Uno, createUser(t), createUser(t))
	g := loadForPlay(t, id)
	player := g.CurrentPlayerID
	in := attachConn(t, player)
	unlock := svc.lockGame(id)
	svc.handleTurnTimeout(ctx, id, g)
	unlock()
	st := readUno(t, in, message.TypeUnoState)
	if st.CurrentPlayer == player || st.MissedTurns != 1 || len(st.Hand) != 8 || st.DrawnCard != "" {
		t.Errorf("state = %+v", st)
	}
	var missed message.TurnMissed
	if err := json.Unmarshal(in.next(t), &missed); err != nil || missed.Action != message.MissedActionDraw || len(missed.Cards) != 1 || missed.Cards[0] != st.Hand[7] {
		t.Errorf("missed = %+v, %v", missed, err)
	}
}
