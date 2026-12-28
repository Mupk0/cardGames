import { setGame, state } from "../../state";
import type { UnoState } from "./state";

export function setUno(change: Partial<UnoState>): void {
  setGame({ uno: { ...state.gameState.uno, ...change } });
}
