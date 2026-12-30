package play

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/google/uuid"
)

// createKind saves a new game of this kind as the lobby does.
func createKind(t *testing.T, kind string, players ...string) (gameID string) {
	t.Helper()
	position, err := games.All().New(kind, players)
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
		ID: gameID, Kind: kind, PlayerIDs: players, CurrentPlayerID: position.CurrentPlayer(), Position: data,
		StartTime: now, TurnStartTime: now, Unrated: slices.Contains(players, db.BotID),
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

func createTwentyOne(t *testing.T, players ...string) (gameID string) {
	t.Helper()
	return createKind(t, games.TwentyOne, players...)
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

func readWatchedDeal(t *testing.T, in *inbox) message.TwentyOneState {
	t.Helper()
	raw := in.next(t)
	var msg message.TwentyOneState
	if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != message.TypeTwentyOneWatchState || len(msg.Hand) != 0 || msg.Points != 0 {
		t.Fatalf("the watcher got %s", raw)
	}
	return msg
}

func TestTwentyOneIsPlayedToTheEnd(t *testing.T) {
	ctx := context.Background()
	ann, bob := createUser(t), createUser(t)
	id := createTwentyOne(t, ann, bob)
	in := map[string]*inbox{ann: attachConn(t, ann), bob: attachConn(t, bob)}
	watcher := createUser(t)
	watching := attachConn(t, watcher)
	svc.Watch(ctx, watcher, id)
	readWatchedDeal(t, watching)
	telemetry.RegisterKinds(maps.Keys(games.All()))
	const finishedGames = `cardsgo_games_finished_total{kind="twenty_one"}`
	finishedBefore := metric(t, finishedGames)
	loser, moves := "", 0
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
		if watched := readWatchedDeal(t, watching); watched.CurrentPlayer != st.CurrentPlayer || watched.Finished != st.Finished {
			t.Fatalf("ann got %+v, the watcher got %+v", st, watched)
		}
		if player = st.CurrentPlayer; st.Finished {
			loser = st.Winner
			if st.FinishReason != message.FinishReasonDeals || st.Won[st.Winner] >= st.DealsToWin || st.LastDeal == nil {
				t.Errorf("the last state = %+v", st)
			}
			break
		}
	}
	if n := metric(t, finishedGames) - finishedBefore; n != 1 {
		t.Errorf("%v finished games of Twenty-one are counted", n)
	}
	for _, player := range []string{ann, bob} {
		want := stats{1, 0, 1512}
		if player == loser {
			want = stats{0, 1, 1488}
		}
		if got := loadStatsIn(t, games.TwentyOne, player); got != want {
			t.Errorf("in Twenty-one %+v, want %+v", got, want)
		}
		if got := loadStats(t, player); got != (stats{0, 0, 1500}) {
			t.Errorf("Durak has changed too: %+v", got)
		}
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
