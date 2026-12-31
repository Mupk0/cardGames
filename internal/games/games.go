// Package games connects the rules of every kind of game with package play, which runs games without knowing
// their rules. It translates commands into moves and positions into messages.
package games

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/message"
)

// Engine is one kind of game.
type Engine interface {
	// New returns the first position of a game of these players.
	New(playerIDs []string) (Position, error)
	// Decode returns a position from its JSON, which it checks.
	Decode(data []byte) (Position, error)
	// BotMove returns the next command of a bot whose turn it is. It gets only the View for the bot, and never the
	// position: so the bot cannot know more than a player in its place.
	BotMove(view any) (message.Move, error)
	// TurnTime returns how long a turn lasts, from the time for a turn in the settings. It is not longer than that.
	TurnTime(setting time.Duration) time.Duration
}

// quickTurn is the time for a turn in the games in which there is less to think about.
func quickTurn(setting time.Duration) time.Duration { return setting * 2 / 3 }

// Position is a game in progress. It is decoded for every action. After an error drop it: it may have changed.
type Position interface {
	json.Marshaler
	// CurrentPlayer returns whose turn it is.
	CurrentPlayer() string
	// Move carries out a command of a player. A move against the rules returns an *apperr.Error, and a command of
	// another game wrongGame.
	Move(playerID string, command message.Move) (Effect, error)
	// Timeout moves for the current player, who has run out of time, and returns what was done: the action and
	// the cards.
	Timeout() (Effect, message.TurnMissed, error)
	// Result reports whether the game is over by the rules, and why. loserID is empty for a draw.
	Result() (loserID, reason string, over bool)
	// HasNews reports whether the last move has ended a part of the game, so that the players have more than usual
	// to look at. The bot waits longer then.
	HasNews() bool
	// View returns the message with the position as a player may see it, or a watcher if viewerID is "". It must
	// not contain anything that this viewer may not know. The game may have been finished by something else than
	// a move, see Table.Finished.
	View(viewerID string, table Table) any
}

// Effect is what a move means for the time of the players.
type Effect struct {
	Played      bool // it counts as a turn, so the player has not left the game
	RestartTurn bool // whoever is to move now gets a full turn
	Private     bool // nobody else may notice the move, not even that there was one
}

// Table is what play knows about a game of any kind.
type Table struct {
	GameID        string
	Players       []message.Player // View fills in the sizes of the hands
	CurrentPlayer string
	Finished      bool
	LoserID       string // empty for a draw and in an unfinished game
	FinishReason  string
	// EndedWhileAway means that the viewer had no connection at the end
	EndedWhileAway bool

	// In seconds
	ElapsedTime, TurnElapsedTime, TurnTimeout int
	// MissedTurns is how many turns in a row the viewer has missed
	MissedTurns, MaxMissedTurns int
}

// State returns the fields that the messages with the state of any game share.
func (t Table) State() message.TableState {
	return message.TableState{
		GameID:          t.GameID,
		Players:         slices.Clone(t.Players),
		CurrentPlayer:   t.CurrentPlayer,
		Finished:        t.Finished,
		Winner:          t.LoserID, // the field is called so, but holds the loser
		FinishReason:    t.FinishReason,
		EndedWhileAway:  t.EndedWhileAway,
		ElapsedTime:     t.ElapsedTime,
		TurnElapsedTime: t.TurnElapsedTime,
		TurnTimeout:     t.TurnTimeout,
		MissedTurns:     t.MissedTurns,
		MaxMissedTurns:  t.MaxMissedTurns,
	}
}

// decodeState reads the state of the rules from its JSON and checks it. The name is for the errors.
func decodeState[S any](name string, data []byte, check func(*S) error) (*S, error) {
	st := new(S)
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("%s: decode: %w", name, err)
	}
	if err := check(st); err != nil {
		return nil, fmt.Errorf("%s: wrong position: %w", name, err)
	}
	return st, nil
}

func setHandSize(players []message.Player, playerID string, size int) {
	for i := range players {
		if players[i].ID == playerID {
			players[i].HandSize = size
		}
	}
}

// Engines are the known games by kind.
type Engines map[string]Engine

// All returns the engines of all games.
func All() Engines {
	return Engines{Durak: durakEngine{}, TwentyOne: twentyOneEngine{}, Uno: unoEngine{}, Poker: pokerEngine{}}
}

// Known returns the kind that a client has asked for, or an error if there is no such game. Clients made for Durak
// only do not name any.
func (e Engines) Known(kind string) (string, error) {
	if kind == "" {
		return Durak, nil
	}
	if _, ok := e[kind]; !ok {
		return "", apperr.New(apperr.InvalidRequest, "Unknown kind of game")
	}
	return kind, nil
}

// New starts a game of the given kind.
func (e Engines) New(kind string, playerIDs []string) (Position, error) {
	engine, err := e.engine(kind)
	if err != nil {
		return nil, err
	}
	return engine.New(playerIDs)
}

// Decode restores a position of a game of the given kind.
func (e Engines) Decode(kind string, data []byte) (Position, error) {
	engine, err := e.engine(kind)
	if err != nil {
		return nil, err
	}
	return engine.Decode(data)
}

// BotMove returns the command of a bot in a game of the given kind, see Engine.
func (e Engines) BotMove(kind string, view any) (message.Move, error) {
	engine, err := e.engine(kind)
	if err != nil {
		return nil, err
	}
	return engine.BotMove(view)
}

// TurnTime returns how long a turn lasts in a game of the given kind, see Engine.
func (e Engines) TurnTime(kind string, setting time.Duration) time.Duration {
	engine, err := e.engine(kind)
	if err != nil {
		return setting
	}
	return engine.TurnTime(setting)
}

// wrongGame is the error for a command that the game of the player does not have.
func wrongGame(command message.Move) error {
	return apperr.New(apperr.WrongGame, fmt.Sprintf("%q is not a move in this game", command.Type()))
}

func (e Engines) engine(kind string) (Engine, error) {
	engine, ok := e[kind]
	if !ok {
		return nil, fmt.Errorf("unknown kind of game %q", kind)
	}
	return engine, nil
}
