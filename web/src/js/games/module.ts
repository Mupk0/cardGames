import type { CardCode, Incoming, ServerTableState } from "../../gameTypes";
import type { TurnMissedMessage } from "../../wsproto/messages.gen";
import type { DropRules } from "../dragDrop";
import type { GameStateShape } from "../state";

/** A row of the panel with the information about the game. */
export interface InfoRow {
  /** The id of the element with the value */
  id: string;
  /** The key of the text */
  label: string;
}

/** The row that every game has. Its value is shown by the common code. */
export const GAME_TIME: InfoRow = { id: "gameTime", label: "game.labelGameTime" };

/** A drawing of our own, as SVG markup, or cards. */
export type Picture = (() => string) | readonly CardCode[];

/**
 * What the rest of the client needs from one kind of game. Everything else about its rules and its table stays
 * in its directory.
 */
export interface GameModule {
  /** The name of the game in the messages. */
  kind: string;
  /** The keys of its name and of the text that goes with a link for a friend. */
  name: string;
  shareText: string;
  /** The keys of the title of its poster, if it is not the name, and of the word that is then next to the rating. */
  sign?: { title: string; word: string };
  /** The key of the aim of the game in one line. */
  slogan: string;
  /** SVG markup for its poster, our own, instead of the cards. */
  drawing?(): string;
  /** The cards on its poster. */
  fan: readonly CardCode[];
  /** Draws a card of this game, face up. */
  createCard(card: CardCode): HTMLElement;
  /** The key of the note about a game in the list of games to watch, with `time` and the size of the deck, `n`. */
  watchNote: string;
  /** The types of the messages with its state. */
  messages: readonly string[];
  /** The part of the state that belongs to this game, and the hand, after a message. `before` must not be changed. */
  applyState(before: GameStateShape, data: ServerTableState): Partial<GameStateShape>;
  /** Called after every change of the game that the module has not made itself, also if another game is on the table. */
  stateChanged(): void;
  /** Called after an error of the server: a move that is shown already may have been refused. */
  moveRefused(): void;
  /** Shows the table, the hands and what the player can do. The names, the time and the result are shown already. */
  render(): void;
  /** What the opponent has just done, in words. The player's own moves are not news. */
  news(before: GameStateShape, after: GameStateShape, playerId: string): string[];
  /** What the server has done for a player who has run out of time; `spoken` is for reading aloud. */
  missedMoveText(message: Incoming<TurnMissedMessage>, spoken: boolean): string;
  /** Where cards can be dragged; without it they cannot be. */
  dropRules?: DropRules;
  /** The buttons of the moves. They are hidden until the module shows them. */
  buttons: readonly {
    id: string;
    label: string;
    move: () => void;
    /** The button usually stays after the move, and so does the focus. */
    stays?: boolean;
  }[];
  info: readonly InfoRow[];
  /** The sections of the rules: the texts are `<section>.title` and `<section>.text`. */
  rules: readonly string[];
  /** The cards under a section of the rules, and what each of them counts, if it is not obvious. */
  rulePictures: Readonly<Record<string, { cards: readonly CardCode[]; notes?: readonly string[] }>>;
  /**
   * How a game can end by its rules: the texts of the result by `finish_reason`. `name` is the loser, and `watched`
   * is for those who are not in the game, about the `winner`; without it they get the text for one. The others are
   * common to all games.
   */
  finishReasons: Readonly<Record<string, { won: string; lost: string; draw?: string; watched?: string }>>;
  /** The posters of the result. `lostTitle` is the key of the title for a player who has lost by the rules. */
  result: { won: Picture; lost: Picture; lostTitle: string };
  /** How long the end by the rules can be looked at before the result covers it, if longer than usual. */
  lastLookMs?(): number;
}

