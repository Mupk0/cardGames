import type { CardCode } from "../../../gameTypes";
import { parseCard } from "../../cards";
import type { DurakMessage, DurakState, TableCards } from "./state";

const ALL_CARDS = 36;

/** The server does not send the number, but every other card is in the deck, on the table or in a hand. */
export function countDiscarded(
  players: readonly { hand_size?: number }[],
  tableCards: Record<string, string | null | undefined>,
  deckSize: number
): number {
  const inHands = players.reduce((sum, p) => sum + (p.hand_size ?? 0), 0);
  const onTable = Object.entries(tableCards).flat().filter(Boolean).length;
  return Math.max(0, ALL_CARDS - deckSize - inHands - onTable);
}

/** The part of Durak after the message. Fields that the message does not have stay as they were. */
export function applyDurakState(game: DurakState, data: DurakMessage): DurakState {
  const next: DurakState = {
    ...game,
    round: data.round ?? game.round,
    deckSize: data.deck_size ?? game.deckSize,
    attackerId: data.attacker_id || game.attackerId,
    defenderId: data.defender_id || game.defenderId,
    phase: data.phase || game.phase,
    pendingAttacks: data.pending_attacks ?? game.pendingAttacks,
    pendingAttacksCount: data.pending_attacks_count ?? game.pendingAttacksCount,
    pendingDefence: data.pending_defence ?? game.pendingDefence,
  };
  if (data.trump_card) {
    next.trumpCard = data.trump_card;
    next.trumpSuit = parseCard(data.trump_card).suit;
  }
  applyTable(game, next, data);
  if (data.players && data.table_cards && data.deck_size !== undefined) {
    next.discardSize = countDiscarded(data.players, data.table_cards, data.deck_size);
  }
  if (data.finished) Object.assign(next, { pendingAttacks: [], pendingAttacksCount: 0, pendingDefence: {} } satisfies Partial<DurakState>);
  return next;
}

/** The same cards as they were put on the table: an object keeps the order in which its keys were added. */
function inOrder(cards: TableCards, order: readonly CardCode[] = []): TableCards {
  const known = order.filter((card) => card in cards);
  return { ...Object.fromEntries(known.map((card) => [card, cards[card]!])), ...cards };
}

/** The cards on the table, and the beaten ones that stay in sight after the table has been cleared. */
function applyTable(game: DurakState, next: DurakState, data: DurakMessage): void {
  if (data.last_defended_pair !== undefined) {
    const pair = data.last_defended_pair;
    next.lastDefendedPair = pair && { attackCard: pair.attack_card, defendCard: pair.defend_card };
  }
  if (data.table_cards !== undefined) {
    next.tableCards = inOrder(data.table_cards, data.table_order);
    if (Object.keys(game.tableCards).length > 0 && Object.keys(data.table_cards).length === 0) {
      const pair = next.lastDefendedPair;
      const beaten = data.last_table ? inOrder(data.last_table, data.table_order) : (pair ? { ...game.tableCards, [pair.attackCard]: pair.defendCard } : game.tableCards);
      next.lastDefendedPair = null;
      // Otherwise the defender has picked the cards up: they disappear at once. So do beaten cards
      // that both players have already seen, while the attacker could throw in more
      const seen = game.phase === "attack" && Object.values(game.tableCards).every(Boolean);
      if (!seen && Object.values(beaten).every(Boolean)) {
        next.showBeatenCards = true;
        next.beatenCardsSnapshot = beaten;
      }
    }
  }
  if (Object.keys(next.tableCards).length > 0 || next.pendingAttacks.length > 0 || next.pendingAttacksCount > 0) {
    next.showBeatenCards = false; // the next attack has begun
    next.beatenCardsSnapshot = null;
  }
}
