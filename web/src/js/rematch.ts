// Another game with the last opponent. It starts when both have asked for it.

import type { Incoming } from "../gameTypes";
import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES, type RematchMessage } from "../wsproto/messages.gen";
import { hasBot } from "./bot";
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

/** Takes the offer of the player back. */
export function declineRematch(): void {
  sendMessage({ type: CLIENT_MESSAGE_TYPES.DECLINE_REMATCH });
  setState({ rematch: null });
}

export function handleRematch(data: Incoming<RematchMessage>): void {
  const { status } = data;
  if (status !== "offered" && status !== "received" && status !== "closed" && status !== "expired") return;
  offerSocket = state.socket;
  setState({ rematch: status, ...(status === "offered" && { isSearchingForGame: false }) });
  showTimeLeft(status === "received" ? (data.seconds ?? 0) : 0);
}

let countdown: Animation[] = [];

/**
 * The colour of the buttons runs out together with the time to accept the offer. The server ends the offer.
 * Both buttons are animated at once, so the time goes on when the player leaves the result for the lobby.
 */
function showTimeLeft(seconds: number): void {
  for (const animation of countdown) animation.cancel();
  countdown = [];
  if (seconds <= 0) return;
  for (const id of ["rematchBtn", "acceptRematchBtn"]) {
    const button = document.getElementById(id);
    if (!button) continue;
    const frames = [{ backgroundSize: "100% 100%" }, { backgroundSize: "0% 100%" }];
    countdown.push(button.animate(frames, { duration: seconds * 1000, fill: "forwards" }));
  }
}

/** Called on every connection when it is known that there is no active game. */
export function forgetOldRematch(): void {
  if (state.rematch && offerSocket !== state.socket) setState({ rematch: null });
}

/** Closes the result of the game. An offer of the opponent is shown in the lobby. */
export function closeResult(): void {
  if (state.rematch === "offered") declineRematch();
  else if (state.rematch === "closed" || state.rematch === "expired") setState({ rematch: null });
  dismissGameResult();
}

const STATUS = { offered: "rematch.offered", received: "rematch.received", closed: "rematch.closed", expired: null } as const;

/** `lobby`: the player sees the lobby, not the result of the game. */
export function renderRematch(lobby: boolean): void {
  const { rematch } = state;
  const possible = !state.gameState.watching && !hasBot(state.gameState.players);
  const status = rematch && STATUS[rematch];
  setText("rematchStatus", status && possible ? t(status) : "");
  // The button says it too, so only screen readers need the text
  document.getElementById("rematchStatus")?.classList.toggle("visually-hidden", rematch === "offered");
  const hasLost = state.gameState.winner === state.playerId; // the field has the id of the loser
  setText("rematchBtn", t(rematch === "received" ? "rematch.accept" : rematch === "offered" ? "rematch.offered" : hasLost ? "rematch.revenge" : "rematch.offer"));
  const button = document.getElementById("rematchBtn") as HTMLButtonElement | null;
  // After a refusal it can be offered again, also to an opponent who has left for the lobby or is searching
  if (button) button.disabled = rematch === "offered";
  button?.classList.toggle("btn--countdown", rematch === "received");
  setVisible("rematchBtn", rematch !== "expired" && possible);
  setVisible("rematchNotice", lobby && rematch === "received");
}
