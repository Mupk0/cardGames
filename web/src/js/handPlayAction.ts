import type { CardCode } from "../gameTypes";

let handPlayHandler: ((card: CardCode) => void) | null = null;

/** Called once from `game` when wiring the client (avoids render ↔ game import cycle). */
export function registerHandPlayHandler(fn: (card: CardCode) => void): void {
  handPlayHandler = fn;
}

export function playCardFromHandUi(card: CardCode): void {
  handPlayHandler?.(card);
}
