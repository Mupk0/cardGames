// Tells ../../gameUi/cardMotion where the cards of Durak are on the table, and whose they are.

import type { MotionGame, TableElements } from "../../gameUi/cardMotion";
import { bottomPlayerId, type GameStateShape, state } from "../../state";

const find = (selector: string) => [...document.querySelectorAll<HTMLElement>(`#tableCards ${selector}`)];

function findCards(): TableElements {
  // The cards chosen for the defence are selected too: they have not been played yet
  const table = find(".table-card-pair .card:not(.card--selected)");
  return {
    table,
    selected: find(".card--selected"),
    hidden: find(".board-card-area--pending .face-down"),
    // When every attack is beaten; otherwise the defender takes the cards
    discarding: table.length === 2 * find(".defend-card-overlay:not(.card--selected)").length,
  };
}

/** The last ones shown. A move may swap the roles at once, but its cards belong to the old ones. */
let shown: { gameId: string | null; attackerId: string | null; defenderId: string | null } | null = null;

/** Call once for every change of the table or the hand. */
export function durakMotion({ gameId, watching, durak }: GameStateShape): MotionGame {
  const now = { gameId, attackerId: durak.attackerId, defenderId: durak.defenderId };
  const { attackerId, defenderId } = shown?.gameId === gameId ? shown : now;
  shown = now;
  return {
    gameId,
    trumpSuit: durak.trumpSuit,
    watching,
    bottomId: bottomPlayerId(state),
    findCards,
    playedBy: (card) => (card.matches(".defend-card-overlay") ? defenderId : attackerId),
    selectorId: attackerId,
    takerId: defenderId,
  };
}
