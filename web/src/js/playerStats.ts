// The rating, the wins and the losses of the player. Every game has its own.

import type { Incoming } from "../gameTypes";
import { getLocale, t } from "../i18n/i18n";
import type { UserInfoMessage } from "../wsproto/messages.gen";
import { type GameModule, modules, shownModule } from "./games";
import { noteRating } from "./gameUi/gameResult";
import { setState, state, statsIn } from "./state";
import { log } from "./utils";

export function handleUserInfo({ data }: Incoming<UserInfoMessage>): void {
  if (!data) return;
  setState({ ratings: data.ratings ?? [] });
  noteRating();
  const { kind, name } = shownModule();
  const { wins, losses, rating } = statsIn(kind);
  log(t("journal.stats", { game: t(name), wins, losses, rating }));
}

let shown = "";

function statsRow({ kind, name }: GameModule): HTMLElement {
  const { wins, losses, rating } = statsIn(kind);
  const row = document.createElement("div");
  row.className = "user-stats__row";
  row.dataset.kind = kind;
  const [game, points, record] = [t(name), String(rating), t("auth.statRecord", { wins, losses })].map((text, i) => {
    const part = document.createElement(i === 2 ? "span" : "strong");
    part.textContent = text;
    return part;
  });
  points.className = "user-stats__rating";
  record.className = "user-stats__record";
  row.append(game, points, record);
  return row;
}

/** The results in every game, for the menu of the player. */
export function renderPlayerStats(): void {
  const next = JSON.stringify([getLocale(), state.ratings]);
  if (next === shown) return;
  shown = next;
  document.getElementById("userStatsRows")?.replaceChildren(...modules.map(statsRow));
}
