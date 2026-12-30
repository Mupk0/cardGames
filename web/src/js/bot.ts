// A game with the bot. The player asks for it on the page of a game, or the server offers it, once in a search, when
// nobody has been found for a while.

import type { GamePlayer, ServerTableState } from "../gameTypes";
import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "../wsproto/messages.gen";
import { setVisible } from "./dom";
import { chosenModule } from "./games";
import { shownName } from "./guest";
import { showWarning } from "./notifications";
import { sendMessage } from "./socket";
import { setState, state } from "./state";

export function handleBotOffer(): void {
  // After a new connection the server does not know that the player has refused already
  if (state.isSearchingForGame && state.botOffer !== "declined") setState({ botOffer: "offered" });
}

/** Accepts the offer, or with a kind begins this game at once. */
function askForBot(kind?: string): void {
  if (!sendMessage({ type: CLIENT_MESSAGE_TYPES.ACCEPT_BOT, ...(kind && { kind }) })) {
    showWarning(t("invite.offline"));
    return;
  }
  setState({ botOffer: null, startingGame: true }); // new_game follows, or an error, and a search goes on
}

export const acceptBot = () => askForBot();
export const playBot = () => askForBot(chosenModule().kind);

/** The server is not told: the search goes on as it was. */
export function declineBot(): void {
  setState({ botOffer: "declined" });
  document.getElementById("searchBtn")?.focus(); // the pressed button has disappeared
}

export function renderBotOffer(): void {
  setVisible("botOffer", state.isSearchingForGame && state.connected && state.botOffer === "offered");
}

/** The names of the bot and guests are translated: those from the server are for other clients. */
export function withShownNames(data: ServerTableState): ServerTableState {
  if (!data.players) return data;
  return { ...data, players: data.players.map((p) => ({ ...p, username: p.bot ? t("bot.name") : p.username && shownName(p.username) })) };
}

export function hasBot(players: readonly GamePlayer[]): boolean {
  return players.some((p) => p.bot);
}
