package play

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/game/durak"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/google/uuid"
)

// newBotTestService has a bot that does not make the tests wait.
func newBotTestService() *Service {
	s := newTestService()
	s.botDelay = 10 * time.Millisecond
	return s
}

// createBotGame saves an unrated game of a new player with the bot; hearts are trumps.
func createBotGame(t *testing.T, botAttacks bool, hand, botHand, deck []string) (gameID, player string) {
	t.Helper()
	player = createUser(t)
	gameID = "bot-" + uuid.NewString()
	attacker, defender := player, db.BotID
	if botAttacks {
		attacker, defender = defender, attacker
	}
	now := time.Now().UTC()
	g := &durakGame{
		GameModel: &db.GameModel{
			ID: gameID, Kind: games.Durak, PlayerIDs: []string{player, db.BotID}, CurrentPlayerID: attacker,
			StartTime: now, TurnStartTime: now, Unrated: true,
		},
		durakState: durakState{durak.State{
			Players:    []durak.Player{{ID: player, Hand: hand}, {ID: db.BotID, Hand: botHand}},
			AttackerID: attacker, DefenderID: defender, Phase: durak.PhaseAttack, TrumpCard: "2H", Deck: deck,
		}},
	}
	if err := repo.CreateGame(context.Background(), g.model(t)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { deleteGame(gameID) })
	return gameID, player
}

func TestBotPlaysToTheEnd(t *testing.T) {
	ctx := context.Background()
	s := newBotTestService()
	position, err := games.All().New(games.Durak, []string{db.BotID, uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(position)
	var dealt durak.State
	if err := json.Unmarshal(data, &dealt); err != nil {
		t.Fatal(err)
	}
	gameID, player := createBotGame(t, true, dealt.Players[1].Hand, dealt.Players[0].Hand, dealt.Deck)
	// The trump card must be the one of the deck
	g := loadGame(t, gameID)
	g.TrumpCard = dealt.TrumpCard
	saveGame(t, g)

	before := loadStats(t, player)
	in := attachConn(t, player)
	if !s.Resume(ctx, player) { // the first move of the bot is not scheduled otherwise, as after a restart
		t.Fatal("no game")
	}
	for range 2000 {
		msg := readState(t, in)
		for _, p := range msg.Players {
			if p.Bot != (p.ID == db.BotID) || p.Bot && p.Username != "Bot" {
				t.Fatalf("player %+v", p)
			}
		}
		if msg.Finished {
			if after := loadStats(t, player); after != before {
				t.Errorf("stats changed from %v to %v", before, after)
			}
			return
		}
		if msg.CurrentPlayer != player {
			continue
		}
		command, err := games.All().BotMove(games.Durak, &msg)
		if err != nil {
			t.Fatal(err)
		}
		s.Move(ctx, player, command)
	}
	t.Fatal("the game does not end")
}

func TestBotTurnIsLogged(t *testing.T) {
	s := newBotTestService()
	gameID, player := createBotGame(t, true, []string{"8S", "KC"}, []string{"7S", "7D", "KS"}, nil)
	in := attachConn(t, player)
	s.Resume(context.Background(), player)
	readState(t, in)
	if msg := readState(t, in); len(msg.TableCards) != 2 || msg.CurrentPlayer != player {
		t.Errorf("table %v, current player %s", msg.TableCards, msg.CurrentPlayer)
	}
	var actions []string
	for _, e := range loadEvents(t, gameID)[1:] {
		if e.PlayerID != db.BotID {
			t.Errorf("%s of the player %q", e.Action, e.PlayerID)
		}
		actions = append(actions, e.Action)
	}
	if len(actions) != 3 || actions[2] != message.TypeEndTurn {
		t.Errorf("actions = %v", actions)
	}
}

// The player who does not move against the bot loses as in any other game.
func TestPlayerAbandonsGameWithBot(t *testing.T) {
	ctx := context.Background()
	s := newBotTestService()
	gameID, player := createBotGame(t, false, []string{"6S", "KC"}, []string{"7S", "7D"}, []string{"AS", "2H"})
	gs := s.inMemory(gameID)
	for range maxMissedTurns - 1 {
		gs.recordMissedTurn(player)
	}
	in := attachConn(t, player)
	unlock := s.lockGame(gameID)
	s.handleTurnTimeout(ctx, gameID, loadForPlay(t, gameID))
	unlock()
	if msg := readState(t, in); !msg.Finished || msg.Winner != player || msg.FinishReason != message.FinishReasonMissedTurns {
		t.Errorf("finished=%v, loser %q, reason %q", msg.Finished, msg.Winner, msg.FinishReason)
	}
}

func TestBotIsScheduledOnce(t *testing.T) {
	gs := &GameState{}
	if !gs.startThinking() || gs.startThinking() {
		t.Error("two moves are scheduled at once")
	}
	gs.stopThinking()
	if !gs.startThinking() {
		t.Error("the bot does not move any more")
	}
}
