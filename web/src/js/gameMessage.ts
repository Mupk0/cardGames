// What a `game_state` message changes. No page, no timers and no other modules' state: only the game before and after.

import type { ServerGameStatePayload } from "../gameTypes";
import { parseCard } from "./cards";
import type { GameStateShape } from "./state";

const ALL_CARDS = 36;

/** The server does not send the number, but every other card is in the deck, on the table or in a hand. */
export function countDiscarded(
  players: readonly { hand_size?: number }[],
  tableCards: Record<string, string | null | undefined>,
  deckSize: number
): number {
  const inHands = players.reduce((sum, p) => sum + (p.hand_size ?? 0), 0);
  const onTable = Object.entries(tableCards).flat().filter(Boolean).length;
  return Math.max(0, ALL_CARDS - deckSize - inHands - onTable);
}

/** The game after the message. Fields that the message does not have stay as they were. */
export function applyGameState(game: GameStateShape, data: ServerGameStatePayload, now: number): GameStateShape {
  const next: GameStateShape = {
    ...game,
    open: game.open || !!data.game_id || !!data.finished,
    gameId: data.game_id || game.gameId,
    finished: data.finished ?? game.finished,
    hand: data.hand ?? game.hand,
    round: data.round ?? game.round,
    deckSize: data.deck_size ?? game.deckSize,
    attackerId: data.attacker_id || game.attackerId,
    defenderId: data.defender_id || game.defenderId,
    phase: data.phase || game.phase,
    pendingAttacks: data.pending_attacks ?? game.pendingAttacks,
    pendingAttacksCount: data.pending_attacks_count ?? game.pendingAttacksCount,
    players: data.players ?? game.players,
    turnTimeout: data.turn_timeout || game.turnTimeout,
    missedTurns: data.missed_turns ?? 0,
    maxMissedTurns: data.max_missed_turns ?? 0,
  };
  if (data.winner !== undefined) next.winner = data.winner;
  if (data.trump_card) {
    next.trumpCard = data.trump_card;
    next.trumpSuit = parseCard(data.trump_card).suit;
  }
  applyTable(game, next, data);
  if (data.players && data.table_cards && data.deck_size !== undefined) {
    next.discardSize = countDiscarded(data.players, data.table_cards, data.deck_size);
  }
  applyTime(game, next, data, now);
  if (data.finished) {
    Object.assign(next, {
      gameId: null, // there is nothing to return to
      pendingAttacks: [],
      pendingAttacksCount: 0,
      gameStartTime: null,
      elapsedTime: data.elapsed_time ?? 0,
      turnElapsedTime: 0,
      lastTurnElapsedTime: 0,
      lastTurnElapsedTimeUpdate: null,
    } satisfies Partial<GameStateShape>);
  }
  return next;
}

/** The cards on the table, and the beaten ones that stay in sight after the table has been cleared. */
function applyTable(game: GameStateShape, next: GameStateShape, data: ServerGameStatePayload): void {
  if (data.last_defended_pair !== undefined) {
    const pair = data.last_defended_pair;
    next.lastDefendedPair = pair && { attackCard: pair.attack_card, defendCard: pair.defend_card };
  }
  if (data.table_cards !== undefined) {
    next.tableCards = data.table_cards;
    if (Object.keys(game.tableCards).length > 0 && Object.keys(data.table_cards).length === 0) {
      const pair = next.lastDefendedPair;
      const beaten = pair ? { ...game.tableCards, [pair.attackCard]: pair.defendCard } : game.tableCards;
      next.lastDefendedPair = null;
      // Otherwise the defender has picked the cards up: they disappear at once. So do beaten cards
      // that both players have already seen, while the attacker could throw in more
      const seen = game.phase === "attack" && Object.values(game.tableCards).every(Boolean);
      if (!seen && Object.values(beaten).every(Boolean)) {
        next.showBeatenCards = true;
        next.beatenCardsSnapshot = beaten;
      }
    }
  }
  if (Object.keys(next.tableCards).length > 0 || next.pendingAttacks.length > 0 || next.pendingAttacksCount > 0) {
    next.showBeatenCards = false; // the next attack has begun
    next.beatenCardsSnapshot = null;
  }
}

/** The server's times are exact; between its messages the client counts on from them. */
function applyTime(game: GameStateShape, next: GameStateShape, data: ServerGameStatePayload, now: number): void {
  if (data.current_player !== undefined) {
    next.currentPlayer = data.current_player;
    if (data.current_player !== game.currentPlayer) {
      next.lastTurnElapsedTime = 0;
      next.lastTurnElapsedTimeUpdate = null;
      if (!data.current_player) next.turnElapsedTime = 0;
    }
  }
  if (data.elapsed_time !== undefined) {
    next.elapsedTime = data.elapsed_time;
    next.gameStartTime ??= now - data.elapsed_time * 1000;
  }
  if (data.turn_elapsed_time !== undefined) {
    next.turnElapsedTime = data.turn_elapsed_time;
    next.lastTurnElapsedTime = data.turn_elapsed_time;
    next.lastTurnElapsedTimeUpdate = now;
  }
}
