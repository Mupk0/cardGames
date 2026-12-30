package play

import (
	"context"
	"testing"

	"github.com/Mupk0/cardGames/internal/message"
)

func TestAbsentPlayerLearnsTheResultOnce(t *testing.T) {
	ctx := context.Background()
	s := newTestService()
	id, attacker, defender := createGame(t, []string{"6S", "9D"}, []string{"7S", "8D"}, nil)
	in := attachConn(t, defender)
	for range maxMissedTurns - 1 {
		s.inMemory(id).recordMissedTurn(attacker)
	}
	s.handleTurnTimeout(ctx, id, loadForPlay(t, id))
	if msg := readState(t, in); !msg.Finished || msg.EndedWhileAway {
		t.Errorf("the winner, who is connected, got %+v", msg.TableState)
	}
	s.SendMissedResult(ctx, defender)
	nothingMore(t, in)

	back := attachConn(t, attacker)
	if s.Resume(ctx, attacker) {
		t.Fatal("the finished game goes on")
	}
	s.SendMissedResult(ctx, attacker)
	msg := readState(t, back)
	if msg.GameID != id || !msg.Finished || !msg.EndedWhileAway || msg.Winner != attacker || msg.FinishReason != message.FinishReasonMissedTurns {
		t.Errorf("the loser got %+v", msg.TableState)
	}
	s.SendMissedResult(ctx, attacker)
	nothingMore(t, back)
}

func TestOnlyTheLastGameIsAMissedResult(t *testing.T) {
	ctx := context.Background()
	s := newTestService()
	first, attacker, defender := createGame(t, []string{"6S"}, []string{"7S"}, nil)
	makeUnrated(t, first) // it is told about too
	in := attachConn(t, defender)
	s.GiveUp(ctx, defender)
	readState(t, in)

	g := loadGame(t, first)
	g.ID, g.Finished, g.WinnerID, g.FinishReason, g.CurrentPlayerID = "it-2-"+first, false, "", "", attacker
	if err := repo.CreateGame(ctx, g.model(t)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { deleteGame(g.ID) })
	back := attachConn(t, attacker)
	s.GiveUp(ctx, defender)
	if msg := readState(t, back); msg.GameID != g.ID || msg.EndedWhileAway {
		t.Errorf("the end of the second game = %+v", msg.TableState)
	}
	s.SendMissedResult(ctx, attacker)
	nothingMore(t, back)
}

func TestMissedResultOfUnratedGame(t *testing.T) {
	ctx := context.Background()
	s := newTestService()
	id, attacker, defender := createGame(t, []string{"6S"}, []string{"7S"}, nil)
	makeUnrated(t, id)
	attachConn(t, defender)
	s.GiveUp(ctx, defender)
	back := attachConn(t, attacker)
	s.SendMissedResult(ctx, attacker)
	if msg := readState(t, back); msg.GameID != id || msg.Winner != defender || !msg.EndedWhileAway {
		t.Errorf("the winner got %+v", msg.TableState)
	}
}
