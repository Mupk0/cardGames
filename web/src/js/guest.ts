// A guest plays without an account: only with other guests, the bot or by the link of a friend, and without a rating.

import { t } from "../i18n/i18n";
import { setDialogOpen, setText, setVisible } from "./dom";
import { currentScreen, state } from "./state";

/** The names that the server gives to guests, see util.GuestNamePrefix. */
const GUEST_NAME = /^guest-(\d+)$/;

/** The name to show: that of a guest is in the language of the page, for example "Guest 48213". */
export function shownName(username: string): string {
  const number = GUEST_NAME.exec(username)?.[1];
  return number ? t("guest.name", { number }) : username;
}

/** The dialogs about an account. They are offered only between games. */
export function closeGuestDialogs(): void {
  setDialogOpen("upgradeDialog", false);
  setDialogOpen("leaveGuestDialog", false);
}

/** What a guest sees instead of the rating, the history and the logout. */
export function renderGuest(): void {
  const { guest } = state;
  const screen = currentScreen(state);
  const free = screen === "lobby" || screen === "result";
  document.getElementById("userAvatar")?.classList.toggle("player-menu__avatar--guest", guest);
  for (const id of ["menuGuestText", "menuUpgradeBtn", "menuLoginBtn"]) setVisible(id, guest && free);
  document.getElementById("playerMenuItems")?.classList.toggle("player-menu__items--guest", guest);
  setVisible("menuRatings", !guest);
  setVisible("watchBtn", !guest && free);
  setVisible("watchKindBtn", !guest && screen === "lobby"); // a search would go on unseen behind the watched table
  for (const id of ["historyBtn", "logoutBtn"]) setVisible(id, !guest);
  setVisible("guestBanner", guest && screen === "lobby" && !state.gamePage);
  setVisible("resultGuestOffer", guest);
  setText("giveUpDialogText", t(guest ? "game.giveUpConfirm.textUnrated" : "game.giveUpConfirm.text"));
}
