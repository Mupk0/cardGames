// Shows the game: what all games have here, the table and the hands by the module of the game (see ./games).
//
// Each patch function rebuilds a subtree from a plain data slice. To avoid the
// cost of rebuilding identical subtrees on every WS update, slices are
// memoized via `shouldApplySlice` (./gameUi/sliceCache). Timer-driven patches
// stay unconditional because their visible output depends on `Date.now()`
// even when the slice itself is stable.

import { setText } from "./dom";
import { withErrorBoundary } from "./errorHandler";
import { currentModule } from "./games";
import { showGameParts } from "./gameUi/gameParts";
import { type GameHudPatchSlice, patchGameHudFromSlice } from "./gameUi/patchHud";
import { shouldApplySlice } from "./gameUi/sliceCache";
import { state } from "./state";
import { patchGameTimeDisplayFromSlice, updateTurnTimeDisplay } from "./timers";
import { renderWatchControls } from "./watch";

function renderHud(): void {
  const { gameId, finished, gameStartTime, elapsedTime, currentPlayer, players, winner, missedTurns, maxMissedTurns, watching } =
    state.gameState;
  if (gameId) setText("gameId", gameId); // a finished game has none, and the last one stays
  patchGameTimeDisplayFromSlice({ finished, gameStartTime, elapsedTime });
  const slice: GameHudPatchSlice = {
    currentPlayer, playerId: state.playerId, players, finished, winner, missedTurns, maxMissedTurns, watching,
  };
  if (shouldApplySlice("hud", slice)) patchGameHudFromSlice(slice);
  updateTurnTimeDisplay(); // after the HUD, which says whose avatar is whose
}

/** Shows the game, unless it has only been announced and its cards are still on the way. */
export const renderGame = withErrorBoundary(() => {
  if (state.gameState.players.length === 0) return;
  showGameParts();
  renderWatchControls();
  renderHud();
  currentModule().render();
}, "GameRenderer");
