package play

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/games"
	"github.com/Mupk0/cardsGo/internal/message"
	"github.com/google/uuid"
)

// createTwentyOne saves a new game as the lobby does.
func createTwentyOne(t *testing.T, players ...string) (gameID string) {
	t.Helper()
	position, err := games.All().New(games.TwentyOne, players)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(position)
	if err != nil {
		t.Fatal(err)
	}
	gameID = "it-" + uuid.NewString()
	now := time.Now().UTC()
	g := &db.GameModel{
		ID: gameID, Kind: games.TwentyOne, PlayerIDs: players, CurrentPlayerID: position.CurrentPlayer(), Position: data,
		StartTime: now, TurnStartTime: now, Unrated: true,
	}
	if err := repo.CreateGame(context.Background(), g); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		svc.clearGameState(gameID)
		deleteGame(gameID)
	})
	return gameID
}

func readTwentyOne(t *testing.T, in *inbox) message.TwentyOneState {
	t.Helper()
	raw := in.next(t)
	var msg message.TwentyOneState
	if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != message.TypeTwentyOneState {
		t.Fatalf("message = %s", raw)
	}
	return msg
}

func TestTwentyOneIsPlayedToTheEnd(t *testing.T) {
	ctx := context.Background()
	ann, bob := createUser(t), createUser(t)
	before := loadStats(t, ann)
	id := createTwentyOne(t, ann, bob)
	in := map[string]*inbox{ann: attachConn(t, ann), bob: attachConn(t, bob)}
	moves := 0
	for player := loadForPlay(t, id).CurrentPlayerID; ; moves++ {
		if moves > 200 {
			t.Fatal("the game does not end")
		}
		g := loadForPlay(t, id)
		command, err := games.All().BotMove(g.Kind, g.position.View(player, svc.table(ctx, g)))
		if err != nil {
			t.Fatal(err)
		}
		svc.Move(ctx, player, command)
		st := readTwentyOne(t, in[ann])
		if other := readTwentyOne(t, in[bob]); other.CurrentPlayer != st.CurrentPlayer || other.Deal != st.Deal {
			t.Fatalf("ann got %+v, bob got %+v", st, other)
		}
		if player = st.CurrentPlayer; st.Finished {
			if st.FinishReason != message.FinishReasonDeals || st.Won[st.Winner] >= st.DealsToWin || st.LastDeal == nil {
				t.Errorf("the last state = %+v", st)
			}
			break
		}
	}
	if after := loadStats(t, ann); after != before {
		t.Errorf("statistics changed from %+v to %+v", before, after)
	}
	if events := loadEvents(t, id); len(events) != moves+2 { // the start and every move
		t.Errorf("%d events after %d moves", len(events), moves+1)
	}
}

func TestTwentyOneWithTheBot(t *testing.T) {
	ctx := context.Background()
	s := newBotTestService()
	player := createUser(t)
	createTwentyOne(t, player, db.BotID)
	in := attachConn(t, player)
	if !s.Resume(ctx, player) {
		t.Fatal("no game")
	}
	for range 400 {
		st := readTwentyOne(t, in)
		if st.Finished {
			return
		}
		if st.CurrentPlayer != player {
			continue
		}
		command, err := games.All().BotMove(games.TwentyOne, &st)
		if err != nil {
			t.Fatal(err)
		}
		s.Move(ctx, player, command)
	}
	t.Fatal("the game does not end")
}

func TestTwentyOneTimeoutAndForeignMoves(t *testing.T) {
	ctx := context.Background()
	id := createTwentyOne(t, createUser(t), createUser(t))
	g := loadForPlay(t, id)
	player := g.CurrentPlayerID
	in := attachConn(t, player)
	endTurn(ctx, svc, player)
	if got := readError(t, in); got != `"end_turn" is not a move in this game` {
		t.Errorf("error = %q", got)
	}
	unlock := svc.lockGame(id)
	svc.handleTurnTimeout(ctx, id, g)
	unlock()
	if st := readTwentyOne(t, in); st.CurrentPlayer != st.DealerID || st.MissedTurns != 1 {
		t.Errorf("state = %+v", st)
	}
	var missed message.TurnMissed
	if err := json.Unmarshal(in.next(t), &missed); err != nil || missed.Action != message.MissedActionStand || missed.GameID != id {
		t.Errorf("missed = %+v, %v", missed, err)
	}
}
