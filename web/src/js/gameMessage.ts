// What a message with the state of a game changes. No page, no timers and no other modules' state: only the game before and after.

import type { ServerTableState } from "../gameTypes";
import { currentModule, moduleOfMessage } from "./games";
import type { GameStateShape } from "./state";

/** The game after the message. Fields that the message does not have stay as they were. */
export function applyGameState(game: GameStateShape, data: ServerTableState, now: number): GameStateShape {
  const module = moduleOfMessage(data.type) ?? currentModule();
  const next: GameStateShape = {
    ...game,
    kind: module.kind,
    open: game.open || !!data.game_id || !!data.finished,
    gameId: data.game_id || game.gameId,
    finished: data.finished ?? game.finished,
    players: data.players ?? game.players,
    turnTimeout: data.turn_timeout || game.turnTimeout,
    missedTurns: data.missed_turns ?? 0,
    maxMissedTurns: data.max_missed_turns ?? 0,
    ...module.applyState(game, data),
  };
  if (data.winner !== undefined) next.winner = data.winner;
  applyTime(game, next, data, now);
  if (data.finished) {
    Object.assign(next, {
      gameId: null, // there is nothing to return to
      gameStartTime: null,
      elapsedTime: data.elapsed_time ?? 0,
      turnElapsedTime: 0,
      lastTurnElapsedTime: 0,
      lastTurnElapsedTimeUpdate: null,
    } satisfies Partial<GameStateShape>);
  }
  return next;
}

/** The server's times are exact; between its messages the client counts on from them. */
function applyTime(game: GameStateShape, next: GameStateShape, data: ServerTableState, now: number): void {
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
