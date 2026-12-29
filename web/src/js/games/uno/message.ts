import type { GameStateShape } from "../../state";
import { emptyUnoState, type UnoMessage, type UnoState } from "./state";

/** Older cards cannot be seen under these. */
const PILE_MAX = 4;

/** The part of Uno after a message. What the player has begun or sent is over: the message is newer. */
export function applyUnoState(game: GameStateShape, data: UnoMessage): UnoState {
  const sameGame = !data.game_id || data.game_id === game.gameId;
  const before = sameGame ? game.uno : emptyUnoState();
  const top = data.top_card;
  // A card may come back from the pile through a new deck
  const under = before.pile.filter((card) => card !== top && !data.hand?.includes(card));
  return {
    pile: top ? [...under, top].slice(-PILE_MAX) : before.pile,
    color: data.color ?? before.color,
    drawnCard: data.drawn_card ?? null,
    deckSize: data.deck_size ?? before.deckSize,
    choosing: null,
    sent: null,
  };
}
