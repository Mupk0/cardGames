// The only place that knows which games there are.

import { durak } from "./durak";
import type { GameModule } from "./module";

/** The game that is being played. There is only one kind so far. */
export function currentModule(): GameModule {
  return durak;
}
