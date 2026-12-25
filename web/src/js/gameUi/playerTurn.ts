import type { TableCards } from "../../gameTypes";
import { parseCard } from "../cards";
import type { GameStateShape } from "../state";

export interface PlayerTurnFlags {
  isMyAttackTurn: boolean;
  isMyDefendTurn: boolean;
  /** The opponent is defending, and I may add cards to the attack meanwhile */
  canThrowIn: boolean;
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
  const canThrowIn = phase === "defend" && isAttacker && !isDefender;
  return { isMyAttackTurn, isMyDefendTurn, canThrowIn };
}

/** Cards that may attack in one round (matches the server) */
const MAX_ATTACK_CARDS = 6;

export interface AttackContext {
  tableCards: TableCards;
  pendingAttacks: string[];
  defenderHandSize: number;
}

export function attackContext(gameState: GameStateShape): AttackContext {
  const defender = gameState.players?.find((p) => p.id === gameState.defenderId);
  return {
    tableCards: gameState.tableCards || {},
    pendingAttacks: gameState.pendingAttacks || [],
    defenderHandSize: defender ? defender.hand_size ?? defender.hand?.length ?? 0 : Infinity,
  };
}

/** Why the card cannot join the attack, as a text key with parameters; null if it can. The server has the same rules. */
export function attackProblem(card: string, ctx: AttackContext): { key: string; params?: { n: number } } | null {
  const inRound = [...ctx.pendingAttacks, ...Object.entries(ctx.tableCards).flat()].filter(Boolean);
  const rank = parseCard(card).value;
  if (inRound.length > 0 && !inRound.some((c) => parseCard(c).value === rank)) return { key: "hand.sameRankWarning" };
  const attacks = Object.keys(ctx.tableCards).length + ctx.pendingAttacks.length;
  if (attacks >= MAX_ATTACK_CARDS) return { key: "game.play.attackFull", params: { n: MAX_ATTACK_CARDS } };
  const toBeat = Object.values(ctx.tableCards).filter((defence) => !defence).length + ctx.pendingAttacks.length;
  if (toBeat >= ctx.defenderHandSize) return { key: "game.play.tooManyAttacks", params: { n: ctx.defenderHandSize } };
  return null;
}
