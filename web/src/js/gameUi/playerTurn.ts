import type { GameStateShape } from "../state";

export interface PlayerTurnFlags {
  isMyAttackTurn: boolean;
  isMyDefendTurn: boolean;
}

/** Derive attack/defend turn flags for the local player from a game state slice. */
export function getPlayerTurnFlags(
  gameState: GameStateShape,
  playerId: string
): PlayerTurnFlags {
  const isAttacker = gameState.attackerId === playerId;
  const isDefender = gameState.defenderId === playerId;
  const isCurrentPlayer = gameState.currentPlayer === playerId;
  const phase = gameState.phase;
  const isMyAttackTurn = phase === "attack" && isAttacker && isCurrentPlayer;
  const isMyDefendTurn = phase === "defend" && isDefender && isCurrentPlayer;
  return { isMyAttackTurn, isMyDefendTurn };
}
