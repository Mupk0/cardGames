// A game with the bot. The server offers it, once in a search, when nobody has been found for a while.

import type { GamePlayer, ServerGameStatePayload } from "../gameTypes";
import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "../wsproto/messages.gen";
import { setVisible } from "./dom";
import { showWarning } from "./notifications";
import { sendMessage } from "./socket";
import { setState, state } from "./state";

export function handleBotOffer(): void {
  // After a new connection the server does not know that the player has refused already
  if (state.isSearchingForGame && state.botOffer !== "declined") setState({ botOffer: "offered" });
}

export function acceptBot(): void {
  if (!sendMessage({ type: CLIENT_MESSAGE_TYPES.ACCEPT_BOT })) {
    showWarning(t("invite.offline"));
    return;
  }
  setState({ botOffer: null }); // new_game follows, or an error, and the search goes on
}

/** The server is not told: the search goes on as it was. */
export function declineBot(): void {
  setState({ botOffer: "declined" });
  document.getElementById("searchBtn")?.focus(); // the pressed button has disappeared
}

export function renderBotOffer(): void {
  setVisible("botOffer", state.isSearchingForGame && state.connected && state.botOffer === "offered");
}

/** The name of the bot is translated: the one from the server is for other clients. */
export function withBotName(data: ServerGameStatePayload): ServerGameStatePayload {
  if (!data.players?.some((p) => p.bot)) return data;
  return { ...data, players: data.players.map((p) => (p.bot ? { ...p, username: t("bot.name") } : p)) };
}

export function hasBot(players: readonly GamePlayer[]): boolean {
  return players.some((p) => p.bot);
}
