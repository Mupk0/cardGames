// Passes the messages of the server to the modules that they are for.

import type { ServerGameStatePayload } from "../gameTypes";
import { SERVER_MESSAGE_TYPES } from "../wsConstants";
import { updateGameState } from "./game";
import { handleTurnMissed, type TurnMissedMessage } from "./gameUi/missedTurns";
import { handleInvite, handleInviteClosed } from "./invite";
import { handleActiveGame, handleError, handleNewGame, handleUserInfo } from "./lobby";
import { handleRematch } from "./rematch";
import { setState } from "./state";
import { handleGames, handleWatchState, type ListedGame } from "./watch";

export interface ServerMessage {
  type: string;
  game_id?: string;
  online?: number;
  searching?: number;
  [key: string]: unknown;
}

export function handleMessage(data: ServerMessage): void {
  switch (data.type) {
    case SERVER_MESSAGE_TYPES.LOBBY_UPDATE:
      setState({ lobby: { online: data.online ?? 0, searching: data.searching ?? 0 } });
      break;
    case SERVER_MESSAGE_TYPES.INVITE:
      handleInvite(data as { code?: string; host?: boolean });
      break;
    case SERVER_MESSAGE_TYPES.INVITE_CLOSED:
      handleInviteClosed();
      break;
    case SERVER_MESSAGE_TYPES.REMATCH:
      handleRematch(data as { status?: string; seconds?: number });
      break;
    case SERVER_MESSAGE_TYPES.NEW_GAME:
      handleNewGame(data.game_id as string);
      break;
    case SERVER_MESSAGE_TYPES.GAME_STATE:
      // Full game_state payload from server (see docs/websocket_messages.md).
      void updateGameState(data as ServerGameStatePayload);
      break;
    case SERVER_MESSAGE_TYPES.GAMES:
      handleGames(data as { games?: ListedGame[] });
      break;
    case SERVER_MESSAGE_TYPES.WATCH_STATE:
      handleWatchState(data as ServerGameStatePayload);
      break;
    case SERVER_MESSAGE_TYPES.TURN_MISSED:
      handleTurnMissed(data as TurnMissedMessage);
      break;
    case SERVER_MESSAGE_TYPES.ERROR:
      handleError(data as never);
      break;
    case SERVER_MESSAGE_TYPES.USER_INFO:
      handleUserInfo(data as never);
      break;
    case SERVER_MESSAGE_TYPES.ACTIVE_GAME:
      handleActiveGame(data as never);
      break;
    default:
      console.debug(`📥 Unknown message type: ${data.type}`);
  }
}
