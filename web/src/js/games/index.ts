// The only place that knows which games there are.

import { state } from "../state";
import { durak } from "./durak";
import type { GameModule } from "./module";
import { poker } from "./poker";
import { twentyOne } from "./twentyone";
import { uno } from "./uno";

export type { GameModule };

/** In the order of the lobby. */
export const modules: readonly GameModule[] = [durak, twentyOne, uno, poker];

/** Durak for a kind that this page does not know: the server may be newer. */
function moduleOf(kind: string): GameModule {
  return modules.find((m) => m.kind === kind) ?? durak;
}

/** The key of the name of the game, or null if this page does not know the game. */
export function gameNameKey(kind: string | undefined): string | null {
  return modules.find((m) => m.kind === kind)?.name ?? null;
}

/** The game on the table. */
export function currentModule(): GameModule {
  return moduleOf(state.gameState.kind);
}

/** The game that the player has chosen in the lobby. */
export function chosenModule(): GameModule {
  return moduleOf(state.chosenKind);
}

/** The one that the screen is about: the game on the table, or the one chosen in the lobby. */
export function shownModule(): GameModule {
  return state.gameState.open ? currentModule() : chosenModule();
}

/** The game that sends such messages about its state, if there is one. */
export function moduleOfMessage(type: string | undefined): GameModule | undefined {
  return modules.find((m) => m.messages.some((name) => name === type));
}

/** Call after a change of the game. The game that has just left the table is told too: it may have timers. */
export function gameChanged(): void {
  for (const m of modules) m.stateChanged();
}
