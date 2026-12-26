/**
 * Domain types for JSON game_state payloads and client game state.
 * Align with server / docs when the wire format changes.
 */

export type CardCode = string;

export interface GamePlayer {
  id: string;
  username?: string;
  hand_size?: number;
  hand?: CardCode[];
}

/** attack_card -> defend_card (empty string = not defended yet) */
export type TableCards = Record<string, string>;

export interface LastDefendedPair {
  attackCard: CardCode;
  defendCard: CardCode;
}

export interface ServerLastDefendedPair {
  attack_card: string;
  defend_card: string;
}

/** Partial fields from server `game_state` message (snake_case). */
export interface ServerGameStatePayload {
  type?: string;
  game_id?: string;
  finished?: boolean;
  hand?: CardCode[];
  round?: number;
  deck_size?: number;
  current_player?: string | null;
  attacker_id?: string | null;
  defender_id?: string | null;
  phase?: string;
  trump_card?: string | null;
  table_cards?: TableCards;
  /** Selected cards that are not played yet; empty for the defender. */
  pending_attacks?: CardCode[];
  pending_attacks_count?: number;
  players?: GamePlayer[];
  winner?: string | null;
  /** Only in the last message of a game: "cards", "give_up" or "missed_turns". */
  finish_reason?: string;
  elapsed_time?: number;
  turn_elapsed_time?: number;
  /** Seconds a player has for a turn. */
  turn_timeout?: number;
  /** How many turns in a row this player has missed, and how many lose the game. */
  missed_turns?: number;
  max_missed_turns?: number;
  last_defended_pair?: ServerLastDefendedPair | null;
}
