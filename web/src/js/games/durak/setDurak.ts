import { type GameStateShape, setGame, state } from "../../state";
import type { DurakState } from "./state";

/** Changes the part of Durak, and the common part in the same step if it is given. */
export function setDurak(change: Partial<DurakState>, common: Partial<Omit<GameStateShape, "durak">> = {}): void {
  setGame({ ...common, durak: { ...state.gameState.durak, ...change } });
}
