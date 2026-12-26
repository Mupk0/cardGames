import type { CardCode, LastDefendedPair, TableCards } from "../../../gameTypes";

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
  showBeatenCards: boolean;
  beatenCardsSnapshot: TableCards | null;
  lastDefendedPair: LastDefendedPair | null;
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
    showBeatenCards: false,
    beatenCardsSnapshot: null,
    lastDefendedPair: null,
  };
}
