// Package db provides optimized serialization utilities for game state.
package db

import (
	"encoding/json"
	"fmt"
)

// marshalSliceToStrings efficiently marshals a string slice to JSON.
// Optimized for []string which is the most common type we serialize.
func marshalSliceToStrings(slice []string) ([]byte, error) {
	if len(slice) == 0 {
		return []byte("[]"), nil
	}
	// For string slices, we can optimize by pre-allocating buffer
	// Estimate: 4 bytes per card (e.g., "AS,") + 2 for brackets
	estimatedSize := len(slice)*4 + 2
	buf := make([]byte, 0, estimatedSize)
	buf = append(buf, '[')
	for i, s := range slice {
		if i > 0 {
			buf = append(buf, ',')
		}
		encoded, err := json.Marshal(s)
		if err != nil {
			return nil, fmt.Errorf("marshal slice to strings: marshal string element: %w", err)
		}
		buf = append(buf, encoded...)
	}
	buf = append(buf, ']')
	return buf, nil
}

// marshalGameArrays efficiently marshals game arrays (deck, pending attacks, discarded cards).
// Uses optimized marshaling for string slices.
func marshalGameArrays(deck, pendingAttacks, discardedCards []string) (deckJSON, pendingAttacksJSON, discardedCardsJSON []byte, err error) {
	// Use optimized marshaling for string slices
	deckJSON, err = marshalSliceToStrings(deck)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("marshal game arrays: marshal deck: %w", err)
	}

	pendingAttacksJSON, err = marshalSliceToStrings(pendingAttacks)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("marshal game arrays: marshal pending attacks: %w", err)
	}

	discardedCardsJSON, err = marshalSliceToStrings(discardedCards)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("marshal game arrays: marshal discarded cards: %w", err)
	}

	return deckJSON, pendingAttacksJSON, discardedCardsJSON, nil
}

// marshalHand efficiently marshals a player's hand to JSON.
func marshalHand(hand []string) ([]byte, error) {
	return marshalSliceToStrings(hand)
}

// marshalTableCards serializes the attacker->defender pairs map to a stable JSON object.
// An empty defender value means the attack card is on the table but not yet defended.
func marshalTableCards(table map[string]string) ([]byte, error) {
	if len(table) == 0 {
		return []byte("{}"), nil
	}
	out, err := json.Marshal(table)
	if err != nil {
		return nil, fmt.Errorf("marshal table cards: %w", err)
	}
	return out, nil
}

