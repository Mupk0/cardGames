// Rendering orchestration: composes DOM patches from state slices (see ./gameUi/, ./timers).
//
// Each patch function rebuilds a subtree from a plain data slice. To avoid the
// cost of rebuilding identical subtrees on every WS update, slices are
// memoized via `shouldApplySlice` (./gameUi/sliceCache). Timer-driven patches
// stay unconditional because their visible output depends on `Date.now()`
// even when the slice itself is stable.

import { state } from "./state";
import { withErrorBoundary } from "./errorHandler";
import {
  hudSliceFromGameState,
  patchGameHudFromSlice,
  type GameHudPatchSlice,
} from "./gameUi/patchHud";
import {
  patchGameTableFromSlice,
  type GameTablePatchSlice,
} from "./gameUi/patchTable";
import {
  patchPlayerHandFromSlice,
  type GameHandPatchSlice,
} from "./gameUi/patchHand";
import {
  patchOpponentsHandsFromSlice,
  type OpponentsPatchSlice,
} from "./gameUi/patchOpponents";
import { withCardMotion, withOpponentMotion } from "./gameUi/cardMotion";
import { attackContext, attackProblem, getPlayerTurnFlags } from "./gameUi/playerTurn";
import { shouldApplySlice } from "./gameUi/sliceCache";
import {
  patchGameTimeDisplayFromSlice,
  updateTurnTimeDisplay,
} from "./timers";

const renderGameInternal = () => {
  if (!state || !state.gameState) {
    console.warn("State or gameState is undefined in renderGame");
    return;
  }

  const gs = state.gameState;
  const { isMyAttackTurn, isMyDefendTurn, canThrowIn } = getPlayerTurnFlags(
    gs,
    state.playerId
  );

  const tableCardsToRender =
    gs.showBeatenCards && gs.beatenCardsSnapshot
      ? gs.beatenCardsSnapshot
      : gs.tableCards;

  // The beaten cards are only shown: the moves and the buttons depend on the real table
  const hasCommittedCards = Object.keys(gs.tableCards || {}).length > 0;
  // The opponent's selected cards are hidden until they end the turn: only the number is known
  const hiddenPendingCount =
    gs.attackerId !== state.playerId ? gs.pendingAttacksCount : 0;
  const hasPendingAttacks =
    gs.pendingAttacks?.length > 0 || hiddenPendingCount > 0;

  // Timers depend on wall-clock time, so they always re-render even when the
  // slice is byte-identical to the previous one.
  patchGameTimeDisplayFromSlice({
    finished: gs.finished,
    gameStartTime: gs.gameStartTime,
    elapsedTime: gs.elapsedTime,
  });

  const hudSlice: GameHudPatchSlice = hudSliceFromGameState(
    gs,
    state.playerId,
    hasCommittedCards,
    canThrowIn && gs.hand.some((card) => !attackProblem(card, attackContext(gs)))
  );
  if (shouldApplySlice("hud", hudSlice)) {
    patchGameHudFromSlice(hudSlice);
  }
  updateTurnTimeDisplay(); // after the HUD, which says whose avatar is whose

  const tableSlice: GameTablePatchSlice = {
    tableCardsToRender,
    pendingAttacks: gs.pendingAttacks || [],
    hiddenPendingCount,
    trumpCard: gs.trumpCard,
    trumpSuit: gs.trumpSuit,
    deckSize: gs.deckSize,
    // The beaten cards are still in sight
    discardSize:
      gs.discardSize - (gs.showBeatenCards ? Object.entries(gs.beatenCardsSnapshot ?? {}).flat().length : 0),
    showBeatenCards: gs.showBeatenCards,
    playerId: state.playerId,
    defenderId: gs.defenderId,
    currentPlayer: gs.currentPlayer,
    finished: gs.finished,
    isMyDefendTurn,
    hasPendingAttacks,
    hasCommittedCards: Object.keys(tableCardsToRender || {}).length > 0,
  };
  const handSlice: GameHandPatchSlice = {
    hand: gs.hand,
    pendingAttacks: gs.pendingAttacks || [],
    tableCards: gs.tableCards,
    trumpSuit: gs.trumpSuit,
    finished: gs.finished,
    defenderHandSize: attackContext(gs).defenderHandSize,
    canThrowIn,
    isMyAttackTurn,
    isMyDefendTurn,
  };
  // Both are checked: each check also remembers the slice
  const tableChanged = shouldApplySlice("table", tableSlice);
  const handChanged = shouldApplySlice("hand", handSlice);
  if (tableChanged || handChanged) {
    withCardMotion(gs, () => {
      if (tableChanged) patchGameTableFromSlice(tableSlice);
      if (handChanged) patchPlayerHandFromSlice(handSlice);
    });
  }
};

export const renderGame = withErrorBoundary(renderGameInternal, "GameRenderer");

const renderOpponentsHandsInternal = () => {
  if (!state || !state.gameState) {
    console.warn("State or gameState is undefined in renderOpponentsHands");
    return;
  }

  const gs = state.gameState;
  const slice: OpponentsPatchSlice = {
    players: gs.players,
    playerId: state.playerId,
    attackerId: gs.attackerId,
    pendingAttacksCount: gs.pendingAttacksCount,
  };
  if (shouldApplySlice("opponents", slice)) {
    withOpponentMotion(gs, () => patchOpponentsHandsFromSlice(slice));
    updateTurnTimeDisplay(); // the avatars are new
  }
};

export const renderOpponentsHands = withErrorBoundary(
  renderOpponentsHandsInternal,
  "OpponentsHandsRenderer"
);
