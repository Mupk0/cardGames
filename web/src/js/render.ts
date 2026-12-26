// Rendering orchestration: composes DOM patches from state slices (see ./gameUi/, ./timers).
//
// Each patch function rebuilds a subtree from a plain data slice. To avoid the
// cost of rebuilding identical subtrees on every WS update, slices are
// memoized via `shouldApplySlice` (./gameUi/sliceCache). Timer-driven patches
// stay unconditional because their visible output depends on `Date.now()`
// even when the slice itself is stable.

import { bottomPlayerId, state } from "./state";
import { renderWatchControls } from "./watch";
import { canBeatAnyAttackCard } from "./cards";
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

/** The player at the bottom: the cards already selected are on the table. */
const watchedHand = (gs: typeof state.gameState): GameHandPatchSlice["watched"] => {
  const player = gs.players[0];
  const selected = gs.attackerId === player?.id ? gs.pendingAttacksCount : 0;
  return player ? { name: player.username || player.id, size: Math.max(0, (player.hand_size ?? 0) - selected) } : null;
};

const renderPlayerSide = () => {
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

  const unbeaten = Object.keys(gs.tableCards || {}).filter((card) => !gs.tableCards[card]);
  const hudSlice: GameHudPatchSlice = hudSliceFromGameState(
    gs,
    state.playerId,
    hasCommittedCards,
    canThrowIn && gs.hand.some((card) => !attackProblem(card, attackContext(gs))),
    isMyDefendTurn && !gs.hand.some((card) => canBeatAnyAttackCard(card, unbeaten, gs.trumpSuit))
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
    watched: gs.watching ? watchedHand(gs) : null,
  };
  // Both are checked: each check also remembers the slice
  const tableChanged = shouldApplySlice("table", tableSlice);
  const handChanged = shouldApplySlice("hand", handSlice);
  if (tableChanged || handChanged) {
    withCardMotion({ ...gs, bottomId: bottomPlayerId(state) }, () => {
      if (tableChanged) patchGameTableFromSlice(tableSlice);
      if (handChanged) patchPlayerHandFromSlice(handSlice);
    });
  }
};

const renderOpponents = () => {
  const gs = state.gameState;
  const slice: OpponentsPatchSlice = {
    players: gs.players,
    playerId: bottomPlayerId(state),
    attackerId: gs.attackerId,
    pendingAttacksCount: gs.pendingAttacksCount,
  };
  if (shouldApplySlice("opponents", slice)) {
    withOpponentMotion(gs, () => patchOpponentsHandsFromSlice(slice));
    updateTurnTimeDisplay(); // the avatars are new
  }
};

/** Shows the game, unless it has only been announced and its cards are still on the way. */
export const renderGame = withErrorBoundary(() => {
  if (state.gameState.players.length === 0) return;
  renderWatchControls();
  renderPlayerSide();
  renderOpponents(); // after the table: the cards may go there from it
}, "GameRenderer");
