/**
 * Domain types of the client. The messages themselves are described in schema/websocket.json, and their types
 * are generated from it: see ./wsproto/messages.gen.
 */

import type { CardCode, Player, TableState } from "./wsproto/messages.gen";

export type { CardCode };

export type GamePlayer = Pick<Player, "id"> & Partial<Player>;

/**
 * A message as the client takes it. The server may be older or newer than an open page, so any field may be
 * missing, and any word may be new.
 */
export type Incoming<T> = { [K in keyof T]?: T[K] extends string | undefined ? string : T[K] };

/**
 * What the state of every game has, for players and for watchers. A field that is missing leaves the game as it was.
 * The rest of the message is known to the module of the game.
 */
export type ServerTableState = Omit<Incoming<TableState>, "players"> & { type?: string; players?: GamePlayer[] };
