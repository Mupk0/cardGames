// Another game with the last opponent. It starts when both have asked for it.

import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "../wsConstants";
import { setText, setVisible } from "./dom";
import { dismissGameResult } from "./gameUi/gameResult";
import { showWarning } from "./notifications";
import { sendMessage } from "./socket";
import { setState, state } from "./state";

/** An offer ends together with the connection on which it was made. */
let offerSocket: WebSocket | null = null;

/** Offers a rematch or accepts the offer of the opponent. */
export function offerRematch(): void {
  if (!sendMessage({ type: CLIENT_MESSAGE_TYPES.OFFER_REMATCH })) showWarning(t("invite.offline"));
}

export function declineRematch(): void {
  sendMessage({ type: CLIENT_MESSAGE_TYPES.DECLINE_REMATCH });
  setState({ rematch: null });
}

export function handleRematch(data: { status?: string }): void {
  const { status } = data;
  if (status !== "offered" && status !== "received" && status !== "closed") return;
  offerSocket = state.socket;
  setState({ rematch: status, ...(status === "offered" && { isSearchingForGame: false }) });
}

/** Called on every connection when it is known that there is no active game. */
export function forgetOldRematch(): void {
  if (state.rematch && offerSocket !== state.socket) setState({ rematch: null });
}

/** Closes the result of the game. An offer of the opponent stays and is shown in the lobby. */
export function closeResult(): void {
  if (state.rematch === "offered") declineRematch();
  else if (state.rematch === "closed") setState({ rematch: null });
  dismissGameResult();
}

const STATUS = { offered: "rematch.offered", received: "rematch.received", closed: "rematch.closed" } as const;

/** `lobby`: the player sees the lobby, not the result of the game. */
export function renderRematch(lobby: boolean): void {
  const { rematch } = state;
  setText("rematchStatus", rematch ? t(STATUS[rematch]) : "");
  setText("rematchBtn", t(rematch === "received" ? "rematch.accept" : "rematch.offer"));
  const button = document.getElementById("rematchBtn") as HTMLButtonElement | null;
  if (button) button.disabled = rematch === "offered" || rematch === "closed";
  setVisible("rematchNotice", lobby && rematch === "received");
}
