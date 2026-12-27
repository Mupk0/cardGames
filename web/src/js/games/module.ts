import type { Incoming, ServerGameStatePayload } from "../../gameTypes";
import type { TurnMissedMessage } from "../../wsproto/messages.gen";
import type { DropRules } from "../dragDrop";
import type { GameStateShape } from "../state";

/**
 * What the rest of the client needs from one kind of game. Everything else about its rules and its table stays
 * in its directory.
 */
export interface GameModule extends DropRules {
  /** The name of the game in the messages. */
  kind: string;
  /** The part of the state that belongs to this game, and the hand, after a message. `before` must not be changed. */
  applyState(before: GameStateShape, data: ServerGameStatePayload): Partial<GameStateShape>;
  /** Called after every change of the game that the module has not made itself. */
  stateChanged(): void;
  /** Called after an error of the server: a move that is shown already may have been refused. */
  moveRefused(): void;
  /** Shows the table, the hands and what the player can do. The names, the time and the result are shown already. */
  render(): void;
  /** What the opponent has just done, in words. The player's own moves are not news. */
  news(before: GameStateShape, after: GameStateShape, playerId: string): string[];
  /** What the server has done for a player who has run out of time; `spoken` is for reading aloud. */
  missedMoveText(message: Incoming<TurnMissedMessage>, spoken: boolean): string;
  /** The buttons of the moves by the id of the element. */
  buttons: Readonly<Record<string, () => void>>;
}

