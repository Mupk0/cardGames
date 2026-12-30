package play

import (
	"context"
	"fmt"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
)

const (
	// botDelay lets the player see what has happened, and throw a card in while the bot is defending.
	botDelay = 1500 * time.Millisecond
	// newsDelay is how many times longer the bot waits when the players have more to look at, see Position.HasNews.
	// By then the client has shown the end of a deal: see finishedDeal.ts.
	newsDelay = 5
	// maxBotCommands is more than any turn needs.
	maxBotCommands = 20
)

// startThinking returns false if a move of the bot is scheduled already.
func (gs *GameState) startThinking() bool {
	gs.Lock()
	defer gs.Unlock()
	if gs.botThinks {
		return false
	}
	gs.botThinks = true
	return true
}

func (gs *GameState) stopThinking() {
	gs.Lock()
	defer gs.Unlock()
	gs.botThinks = false
}

// scheduleBot makes the bot move after a pause if it is its turn. The move is not stored: after a restart it is
// scheduled again when the player connects or the time of the turn is up. The caller must hold the game lock.
func (s *Service) scheduleBot(g *game) {
	if g.Finished || g.CurrentPlayerID != db.BotID {
		return
	}
	gs := s.inMemory(g.ID)
	if !gs.startThinking() {
		return
	}
	gameID, delay := g.ID, s.botDelay
	if g.position.HasNews() {
		delay *= newsDelay
	}
	s.tasks.Go(func() {
		select {
		case <-s.tasks.Context().Done():
			return
		case <-time.After(delay):
		}
		ctx, span := telemetry.StartSpan(context.Background(), "bot move")
		defer span.End()
		s.moveBot(ctx, gameID, gs)
	})
}

// moveBot plays one turn of the bot. If it fails, the turn ends when its time is up.
func (s *Service) moveBot(ctx context.Context, gameID string, gs *GameState) {
	unlock := s.lockGame(gameID)
	defer unlock()
	gs.stopThinking() // before the state is sent: that schedules the next move

	// The game may have changed during the pause
	g, err := s.loadGame(ctx, gameID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading a game of the bot", err, "game_id", gameID)
		return
	}
	if g.Finished || g.CurrentPlayerID != db.BotID {
		return
	}
	if err := s.playBotTurn(ctx, g); err != nil {
		util.LogErrorContext(ctx, "The bot could not move", err, "game_id", gameID)
		return
	}
	s.broadcastState(ctx, g)
}

// playBotTurn carries out commands until one of them counts as a turn: cards are selected one by one.
func (s *Service) playBotTurn(ctx context.Context, g *game) error {
	for range maxBotCommands {
		// The same view that a player gets, and nothing else: the bot must not know the hand of the player
		command, err := s.engines.BotMove(g.Kind, g.position.View(db.BotID, s.table(ctx, g)))
		if err != nil {
			return err
		}
		effect, err := s.applyMove(ctx, g, db.BotID, command)
		if err != nil {
			return fmt.Errorf("%s: %w", command.Type(), err)
		}
		if effect.Played {
			return nil
		}
	}
	return fmt.Errorf("no turn after %d commands", maxBotCommands)
}
