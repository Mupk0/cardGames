import { setGame, state } from "../../state";
import type { PokerState } from "./state";

export function setPoker(change: Partial<PokerState>): void {
  setGame({ poker: { ...state.gameState.poker, ...change } });
}
