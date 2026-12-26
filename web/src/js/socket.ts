// Messages to the server. Opening the connection is in ./websocket: it knows about the modules that only send.

import { encodeClientMessage } from "@wsproto";
import type { ClientMessage } from "../wsproto/messages.gen";
import { state } from "./state";

export function isConnected(): boolean {
  return state.socket?.readyState === WebSocket.OPEN;
}

/** Returns false if there is no connection. */
export function sendMessage(message: ClientMessage): boolean {
  if (!isConnected()) return false;
  state.socket?.send(encodeClientMessage(message));
  return true;
}
