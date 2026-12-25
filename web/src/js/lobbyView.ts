// The picture of the lobby: a fan of cards, or cards face down and the waiting time during the search.

import { createCardElement, createFaceDownCardElement } from "./cards";
import { setText } from "./dom";

const FAN = ["JS", "QH", "KC", "AD"];

let timer: ReturnType<typeof setInterval> | undefined;

/** E.g. "1:05". */
export function formatWait(ms: number): string {
  const seconds = Math.floor(ms / 1000);
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

/** Also called when the language changes: the letters on the cards depend on it. */
export function renderLobbyCards(): void {
  for (const id of ["lobbyFan", "authFan"]) {
    const fan = document.getElementById(id);
    fan?.classList.remove("lobby-fan--deal");
    fan?.replaceChildren(...FAN.map((card) => createCardElement(card)));
  }
  document.getElementById("lobbyBacks")?.replaceChildren(...[0, 1, 2].map(createFaceDownCardElement));
}

/** Once, when the page opens: not again when the language changes. */
export function dealAuthFan(): void {
  document.getElementById("authFan")?.classList.add("lobby-fan--deal");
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
