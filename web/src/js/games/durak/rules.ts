import type { TableCards } from "../../../gameTypes";
import { CardValueOrder, parseCard } from "../../cards";
import type { GameStateShape } from "../../state";
import type { DurakState } from "./state";

// The rules as far as the client needs them for hints. The server checks every move.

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
  const isAttacker = gameState.durak.attackerId === playerId;
  const isDefender = gameState.durak.defenderId === playerId;
  const isCurrentPlayer = gameState.currentPlayer === playerId;
  const phase = gameState.durak.phase;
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
  const defender = gameState.players?.find((p) => p.id === gameState.durak.defenderId);
  return {
    tableCards: gameState.durak.tableCards || {},
    pendingAttacks: gameState.durak.pendingAttacks || [],
    defenderHandSize: defender ? defender.hand_size ?? 0 : Infinity,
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

/** Pure: attack keys on the table that are not defended yet (empty / null / undefined defend slot). */
export function listUndefendedAttackCards(
    tableCards: Record<string, string | null | undefined> | null | undefined
): string[] {
    if (!tableCards) return [];
    return Object.entries(tableCards)
        .filter(([, defendCard]) => !defendCard)
        .map(([attackCard]) => attackCard);
}

/** The attack that has neither been beaten nor has a card chosen for it. */
export function listUncoveredAttackCards({ tableCards, pendingDefence }: Pick<DurakState, "tableCards" | "pendingDefence">): string[] {
    return listUndefendedAttackCards(tableCards).filter((card) => !pendingDefence[card]);
}

// canBeat checks if a defending card can beat an attacking card (matches backend logic)
export function canBeat(attackingCard: string, defendingCard: string, trumpSuit: string | null): boolean {
    const attackParsed = parseCard(attackingCard);
    const defendParsed = parseCard(defendingCard);
    
    // Validate cards
    if (!attackParsed.suit || !defendParsed.suit || !attackParsed.value || !defendParsed.value) {
        return false;
    }
    
    // Validate card values exist
    const attackVal = CardValueOrder[attackParsed.value];
    const defendVal = CardValueOrder[defendParsed.value];
    if (attackVal === undefined || defendVal === undefined) {
        return false;
    }
    
    const attackingIsTrump = attackParsed.suit === trumpSuit;
    const defendingIsTrump = defendParsed.suit === trumpSuit;
    
    // Trump beats non-trump
    if (defendingIsTrump && !attackingIsTrump) {
        return true;
    }
    if (!defendingIsTrump && attackingIsTrump) {
        return false;
    }
    
    // Both are trump or both are non-trump
    if (attackingIsTrump && defendingIsTrump) {
        // Both trump: higher value wins (strictly greater)
        return defendVal > attackVal;
    }
    
    // Both non-trump: must be same suit and higher value
    if (attackParsed.suit !== defendParsed.suit) {
        return false;
    }
    
    // Same suit, non-trump: defending card must have strictly higher value
    return defendVal > attackVal;
}

// canBeatAnyAttackCard checks if a card can beat any of the undefended attack cards
export function canBeatAnyAttackCard(
    card: string,
    undefendedAttackCards: string[],
    trumpSuit: string | null
): boolean {
    if (!undefendedAttackCards || undefendedAttackCards.length === 0) {
        return false;
    }
    
    return undefendedAttackCards.some(attackCard => {
        return canBeat(attackCard, card, trumpSuit);
    });
}

