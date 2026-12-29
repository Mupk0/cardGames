import type { CardCode, Incoming, ServerTableState } from "../../../gameTypes";
import type { TableState, UnoStateMessage } from "../../../wsproto/messages.gen";

/** The fields of `uno_state`. */
export type UnoMessage = ServerTableState & Omit<Incoming<UnoStateMessage>, keyof TableState | "type">;

/** What only Uno has. The rest of the game is in GameStateShape. */
export interface UnoState {
  /** The last played cards, the top one at the end. The server sends only that one, the others were seen before it */
  pile: CardCode[];
  /** In play: of the top card, or the one chosen for a black card */
  color: string;
  /** The card that the player has just drawn and may play now */
  drawnCard: CardCode | null;
  deckSize: number;
  /** A black card that lies on the table and waits until the player chooses a color */
  choosing: CardCode | null;
  /** A move is on its way to the server, and the next one has to wait. A card is shown on the table at once */
  sent: { card?: CardCode; color?: string } | null;
}

export function emptyUnoState(): UnoState {
  return { pile: [], color: "", drawnCard: null, deckSize: 0, choosing: null, sent: null };
}
