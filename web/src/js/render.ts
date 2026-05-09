// Rendering orchestration: composes DOM patches from state slices (see ./gameUi/, ./timers).

import { state } from "./state";
import { withErrorBoundary } from "./errorHandler";
import {
  hudSliceFromGameState,
  patchGameHudFromSlice,
} from "./gameUi/patchHud";
import { patchGameTableFromSlice } from "./gameUi/patchTable";
import { patchPlayerHandFromSlice } from "./gameUi/patchHand";
import { patchOpponentsHandsFromSlice } from "./gameUi/patchOpponents";
import { getPlayerTurnFlags } from "./gameUi/playerTurn";
import {
  patchGameTimeDisplayFromSlice,
  patchTurnTimeDisplayFromSlice,
} from "./timers";

const renderGameInternal = () => {
  if (!state || !state.gameState) {
    console.warn("State or gameState is undefined in renderGame");
    return;
  }

  const gs = state.gameState;
  const { isMyAttackTurn, isMyDefendTurn } = getPlayerTurnFlags(
    gs,
    state.playerId
  );

  const tableCardsToRender =
    gs.showBeatenCards && gs.beatenCardsSnapshot
      ? gs.beatenCardsSnapshot
      : gs.tableCards;

  const hasCommittedCards =
    tableCardsToRender && Object.keys(tableCardsToRender).length > 0;
  const hasPendingAttacks = gs.pendingAttacks && gs.pendingAttacks.length > 0;

  patchGameTimeDisplayFromSlice({
    finished: gs.finished,
    gameStartTime: gs.gameStartTime,
    elapsedTime: gs.elapsedTime,
  });

  patchTurnTimeDisplayFromSlice({
    finished: gs.finished,
    currentPlayer: gs.currentPlayer,
    playerId: state.playerId,
    lastTurnElapsedTimeUpdate: gs.lastTurnElapsedTimeUpdate,
    lastTurnElapsedTime: gs.lastTurnElapsedTime,
    turnElapsedTime: gs.turnElapsedTime,
  });

  patchGameHudFromSlice(
    hudSliceFromGameState(gs, state.playerId, hasCommittedCards)
  );

  patchGameTableFromSlice({
    tableCardsToRender,
    pendingAttacks: gs.pendingAttacks || [],
    trumpCard: gs.trumpCard,
    trumpSuit: gs.trumpSuit,
    deckSize: gs.deckSize,
    showBeatenCards: gs.showBeatenCards,
    playerId: state.playerId,
    defenderId: gs.defenderId,
    currentPlayer: gs.currentPlayer,
    finished: gs.finished,
    isMyDefendTurn,
    hasPendingAttacks: !!hasPendingAttacks,
    hasCommittedCards,
  });

  patchPlayerHandFromSlice({
    hand: gs.hand,
    pendingAttacks: gs.pendingAttacks || [],
    tableCardsToRender,
    trumpSuit: gs.trumpSuit,
    finished: gs.finished,
    isMyAttackTurn,
    isMyDefendTurn,
  });
};

export const renderGame = withErrorBoundary(renderGameInternal, "GameRenderer");

const renderOpponentsHandsInternal = () => {
  if (!state || !state.gameState) {
    console.warn("State or gameState is undefined in renderOpponentsHands");
    return;
  }

  const gs = state.gameState;
  patchOpponentsHandsFromSlice({
    players: gs.players,
    playerId: state.playerId,
    attackerId: gs.attackerId,
    pendingAttacks: gs.pendingAttacks || [],
  });
};

export const renderOpponentsHands = withErrorBoundary(
  renderOpponentsHandsInternal,
  "OpponentsHandsRenderer"
);
