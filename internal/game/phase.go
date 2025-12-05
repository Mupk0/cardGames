// Package game provides game logic and type definitions for the card game.
package game

// GamePhase represents the current phase of a Durak game.
type GamePhase string

const (
	// PhaseAttack is when the attacker is selecting cards to attack with
	PhaseAttack GamePhase = "attack"
	// PhaseDefend is when the defender is selecting cards to defend with
	PhaseDefend GamePhase = "defend"
	// PhasePickup is when the defender must pick up cards from the board
	PhasePickup GamePhase = "pickup"
	// PhaseFinished indicates the game has ended
	PhaseFinished GamePhase = "finished"
)

// String returns the string representation of the game phase.
func (p GamePhase) String() string {
	return string(p)
}

// IsValid checks if the game phase is a valid value.
func (p GamePhase) IsValid() bool {
	return p == PhaseAttack || p == PhaseDefend || p == PhasePickup || p == PhaseFinished
}

// ParseGamePhase parses a string into a GamePhase, returning PhaseAttack as default if invalid.
func ParseGamePhase(s string) GamePhase {
	phase := GamePhase(s)
	if phase.IsValid() {
		return phase
	}
	return PhaseAttack // Default to attack phase
}

