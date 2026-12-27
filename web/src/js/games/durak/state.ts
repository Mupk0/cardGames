import type { CardCode, Incoming, ServerTableState } from "../../../gameTypes";
import type { GameStateMessage, TableState } from "../../../wsproto/messages.gen";

/** The fields of `game_state` and `watch_state`. */
export type DurakMessage = ServerTableState & Omit<Incoming<GameStateMessage>, keyof TableState | "type">;

/** attack_card -> defend_card (empty string = not defended yet) */
export type TableCards = GameStateMessage["table_cards"];

export interface LastDefendedPair {
  attackCard: CardCode;
  defendCard: CardCode;
}

/** A move of the player that has been sent to the server. */
export type SentMove =
  | { type: "attack"; card: CardCode }
  | { type: "unselect"; card: CardCode }
  | { type: "defend"; card: CardCode; attackCard: CardCode }
  | { type: "endDefence"; cards: CardCode[] }
  | { type: "endTurn"; cards: CardCode[] };

/** What only Durak has. The rest of the game is in GameStateShape. */
export interface DurakState {
  round: number;
  deckSize: number;
  /** Cards out of the game */
  discardSize: number;
  attackerId: string | null;
  defenderId: string | null;
  phase: string;
  trumpCard: string | null;
  trumpSuit: string | null;
  tableCards: TableCards;
  pendingAttacks: CardCode[];
  pendingAttacksCount: number;
  /** Attacking card -> the player's card chosen to beat it; it is played at the end of the turn */
  pendingDefence: Record<CardCode, CardCode>;
  showBeatenCards: boolean;
  beatenCardsSnapshot: TableCards | null;
  lastDefendedPair: LastDefendedPair | null;
  /** Shown already, but not confirmed by the server, see ./sentMoves */
  sentMoves: SentMove[];
}

export function emptyDurakState(): DurakState {
  return {
    round: 0,
    deckSize: 0,
    discardSize: 0,
    attackerId: null,
    defenderId: null,
    phase: "attack",
    trumpCard: null,
    trumpSuit: null,
    tableCards: {},
    pendingAttacks: [],
    pendingAttacksCount: 0,
    pendingDefence: {},
    showBeatenCards: false,
    beatenCardsSnapshot: null,
    lastDefendedPair: null,
    sentMoves: [],
  };
}
