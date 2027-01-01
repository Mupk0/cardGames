// The picture of the lobby: the poster of a game, or cards face down and the waiting time during the search.

import { createCardElement, createFaceDownCardElement } from "./cards";
import { t } from "../i18n/i18n";
import { chosenModule, type GameModule, gameNameKey } from "./games";
import { setText, setVisible } from "./dom";
import { canShare, inviteLink } from "./invite";

const FAN = ["JS", "QH", "KC", "AD"];

/** The game whose cards are shown */
let fanKind = "";
let timer: ReturnType<typeof setInterval> | undefined;

/** E.g. "1:05". */
export function formatWait(ms: number): string {
  const seconds = Math.floor(ms / 1000);
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

/** Also called when the language changes: the letters on the cards depend on it. */
export function renderLobbyCards(): void {
  const fan = document.getElementById("authFan");
  fan?.classList.remove("lobby-fan--deal");
  document.getElementById("lobbyFan")?.classList.remove("lobby-fan--deal");
  fan?.replaceChildren(...FAN.map((card) => createCardElement(card)));
  fanKind = "";
  renderLobbyFan();
  document.getElementById("lobbyBacks")?.replaceChildren(...[0, 1].map(createFaceDownCardElement));
}

/** The picture of a poster: the drawing of the game, or its cards. */
export function drawPoster(box: HTMLElement, { drawing, fan, createCard }: GameModule): void {
  box.classList.toggle("poster-art--cards", !drawing);
  if (drawing) box.innerHTML = drawing(); // our own, nothing from the server gets into it
  else box.replaceChildren(...fan.map(createCard));
}

/** The poster of the chosen game. */
export function renderLobbyFan(): void {
  const module = chosenModule();
  if (module.kind === fanKind) return;
  fanKind = module.kind;
  const box = document.getElementById("lobbyFan");
  if (box) drawPoster(box, module);
}

/** Lays out the cards one by one. Call it when they appear, and not when the language changes. */
export function dealFan(id: "authFan" | "lobbyFan"): void {
  document.getElementById(id)?.classList.add("lobby-fan--deal");
}

/** What the host or the guest sees while they wait for each other. */
export function showInvite(invite: { code: string; host: boolean; kind: string } | null): void {
  document.getElementById("lobbySection")?.classList.toggle("lobby--inviting", !!invite);
  setVisible("invitePanel", !!invite);
  if (!invite) return;
  setText("inviteTitle", t(invite.host ? "invite.hostTitle" : "invite.guestTitle"));
  setText("inviteText", t(invite.host ? "invite.hostText" : "invite.guestText"));
  const name = gameNameKey(invite.kind);
  setText("inviteGame", name ? t(name) : "");
  setVisible("inviteLinkRow", invite.host);
  setVisible("shareInviteBtn", canShare());
  const field = document.getElementById("inviteLink") as HTMLInputElement | null;
  const link = inviteLink(invite.code);
  if (field && field.value !== link) field.value = link;
}

export function showSearching(searching: boolean): void {
  document.getElementById("lobbySection")?.classList.toggle("lobby--searching", searching);
  if (!searching) {
    clearInterval(timer);
    timer = undefined;
  } else if (timer === undefined) {
    const start = Date.now();
    const tick = () => setText("searchTime", formatWait(Date.now() - start));
    tick();
    timer = setInterval(tick, 1000);
  }
}
