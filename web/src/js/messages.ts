// Passes the messages of the server to the modules that they are for.

import { SERVER_MESSAGE_TYPES, type ServerMessage } from "../wsproto/messages.gen";
import { handleBotOffer } from "./bot";
import { handleTurnMissed, updateGameState } from "./game";
import { handleInvite, handleInviteClosed } from "./invite";
import { handleActiveGame, handleError, handleNewGame } from "./lobby";
import { handleUserInfo } from "./playerStats";
import { handleRematch } from "./rematch";
import { setState } from "./state";
import { handleGames, handleWatchState } from "./watch";

export function handleMessage(data: ServerMessage): void {
  switch (data.type) {
    case SERVER_MESSAGE_TYPES.LOBBY_UPDATE:
      setState({ lobby: { searching: data.searching_by_kind } });
      break;
    case SERVER_MESSAGE_TYPES.INVITE:
      handleInvite(data);
      break;
    case SERVER_MESSAGE_TYPES.INVITE_CLOSED:
      handleInviteClosed();
      break;
    case SERVER_MESSAGE_TYPES.REMATCH:
      handleRematch(data);
      break;
    case SERVER_MESSAGE_TYPES.BOT_OFFER:
      handleBotOffer();
      break;
    case SERVER_MESSAGE_TYPES.NEW_GAME:
      handleNewGame(data.game_id);
      break;
    case SERVER_MESSAGE_TYPES.GAME_STATE:
    case SERVER_MESSAGE_TYPES.TWENTY_ONE_STATE:
    case SERVER_MESSAGE_TYPES.UNO_STATE:
    case SERVER_MESSAGE_TYPES.POKER_STATE:
      void updateGameState(data);
      break;
    case SERVER_MESSAGE_TYPES.GAMES:
      handleGames(data);
      break;
    case SERVER_MESSAGE_TYPES.WATCH_STATE:
    case SERVER_MESSAGE_TYPES.TWENTY_ONE_WATCH_STATE:
    case SERVER_MESSAGE_TYPES.UNO_WATCH_STATE:
    case SERVER_MESSAGE_TYPES.POKER_WATCH_STATE:
      handleWatchState(data);
      break;
    case SERVER_MESSAGE_TYPES.TURN_MISSED:
      handleTurnMissed(data);
      break;
    case SERVER_MESSAGE_TYPES.ERROR:
      handleError(data);
      break;
    case SERVER_MESSAGE_TYPES.USER_INFO:
      handleUserInfo(data);
      break;
    case SERVER_MESSAGE_TYPES.ACTIVE_GAME:
      handleActiveGame(data);
      break;
    default:
      console.debug(`📥 Unknown message type: ${(data as { type: string }).type}`);
  }
}
