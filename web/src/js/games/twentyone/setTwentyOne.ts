import { setGame, state } from "../../state";
import type { TwentyOneState } from "./state";

export function setTwentyOne(change: Partial<TwentyOneState>): void {
  setGame({ twentyOne: { ...state.gameState.twentyOne, ...change } });
}
