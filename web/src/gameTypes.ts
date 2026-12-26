/**
 * Domain types of the client. The messages themselves are described in schema/websocket.json, and their types
 * are generated from it: see ./wsproto/messages.gen.
 */

import type { CardCode, GameStateMessage, Player } from "./wsproto/messages.gen";

export type { CardCode };

export type GamePlayer = Pick<Player, "id"> & Partial<Player>;

/** attack_card -> defend_card (empty string = not defended yet) */
export type TableCards = GameStateMessage["table_cards"];

export interface LastDefendedPair {
  attackCard: CardCode;
  defendCard: CardCode;
}

/**
 * A message as the client takes it. The server may be older or newer than an open page, so any field may be
 * missing, and any word may be new.
 */
export type Incoming<T> = { [K in keyof T]?: T[K] extends string | undefined ? string : T[K] };

/** The fields of `game_state` and `watch_state`. A field that is missing leaves the game as it was. */
export type ServerGameStatePayload = Omit<Incoming<GameStateMessage>, "players"> & { players?: GamePlayer[] };
