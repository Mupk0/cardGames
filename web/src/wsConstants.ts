/**
 * JSON WebSocket message type strings (client → server and server → client).
 * When migrating to Protocol Buffers, keep names aligned with `proto/cardgame.proto`
 * and import generated codecs from `@wsproto`.
 */

export const CLIENT_MESSAGE_TYPES = {
  SET_READY: "set_ready",
  PLAY_CARD: "play_card",
  UNSELECT_CARD: "unselect_card",
  END_TURN: "end_turn",
  GET_GAME_STATE: "get_game_state",
  GIVE_UP: "give_up",
  PICKUP: "pickup",
  CREATE_INVITE: "create_invite",
  ACCEPT_INVITE: "accept_invite",
  CANCEL_INVITE: "cancel_invite",
  OFFER_REMATCH: "offer_rematch",
  DECLINE_REMATCH: "decline_rematch",
  LEAVE_LOBBY: "leave_lobby",
  GET_USER_INFO: "get_user_info",
  GET_ACTIVE_GAME: "get_active_game",
  LIST_GAMES: "list_games",
  WATCH_GAME: "watch_game",
  STOP_WATCHING: "stop_watching",
} as const;

export const SERVER_MESSAGE_TYPES = {
  LOBBY_UPDATE: "lobby_update",
  INVITE: "invite",
  INVITE_CLOSED: "invite_closed",
  REMATCH: "rematch",
  NEW_GAME: "new_game",
  GAME_STATE: "game_state",
  TURN_MISSED: "turn_missed",
  ERROR: "error",
  USER_INFO: "user_info",
  ACTIVE_GAME: "active_game",
  GAMES: "games",
  WATCH_STATE: "watch_state",
} as const;

/** Outgoing JSON messages (current wire format). */
export type ClientJSONMessage =
  | { type: typeof CLIENT_MESSAGE_TYPES.SET_READY; ready: boolean | string }
  | {
      type: typeof CLIENT_MESSAGE_TYPES.PLAY_CARD;
      card: string;
      card_index?: number;
      defending_card?: string;
      attack_card?: string;
    }
  | { type: typeof CLIENT_MESSAGE_TYPES.UNSELECT_CARD; card: string }
  | { type: typeof CLIENT_MESSAGE_TYPES.END_TURN }
  | { type: typeof CLIENT_MESSAGE_TYPES.GET_GAME_STATE; game_id?: string }
  | { type: typeof CLIENT_MESSAGE_TYPES.GIVE_UP }
  | { type: typeof CLIENT_MESSAGE_TYPES.PICKUP }
  | { type: typeof CLIENT_MESSAGE_TYPES.CREATE_INVITE }
  | { type: typeof CLIENT_MESSAGE_TYPES.ACCEPT_INVITE; code: string }
  | { type: typeof CLIENT_MESSAGE_TYPES.CANCEL_INVITE }
  | { type: typeof CLIENT_MESSAGE_TYPES.OFFER_REMATCH }
  | { type: typeof CLIENT_MESSAGE_TYPES.DECLINE_REMATCH }
  | { type: typeof CLIENT_MESSAGE_TYPES.LEAVE_LOBBY }
  | { type: typeof CLIENT_MESSAGE_TYPES.GET_USER_INFO }
  | { type: typeof CLIENT_MESSAGE_TYPES.GET_ACTIVE_GAME }
  | { type: typeof CLIENT_MESSAGE_TYPES.LIST_GAMES }
  | { type: typeof CLIENT_MESSAGE_TYPES.WATCH_GAME; game_id: string }
  | { type: typeof CLIENT_MESSAGE_TYPES.STOP_WATCHING };
