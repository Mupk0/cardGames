// The rating, the wins and the losses of the player. Every game has its own.

import type { Incoming } from "../gameTypes";
import { getLocale, t } from "../i18n/i18n";
import type { UserInfoMessage } from "../wsproto/messages.gen";
import { type GameModule, modules, shownModule } from "./games";
import { gameBand, posterTitle } from "./gameChoice";
import { noteRating } from "./gameUi/gameResult";
import { openGameHistory, renderHistory } from "./history";
import { setState, state, statsIn } from "./state";
import { log } from "./utils";

export function handleUserInfo({ data }: Incoming<UserInfoMessage>): void {
  if (!data) return;
  setState({ ratings: data.ratings ?? [], guest: data.guest === true });
  noteRating();
  const { kind, name } = shownModule();
  const { wins, losses, rating } = statsIn(kind);
  log(t("journal.stats", { game: t(name), wins, losses, rating }));
}

let shown = "";

function statsRow(module: GameModule): HTMLElement {
  const { wins, losses, rating } = statsIn(module.kind);
  const row = document.createElement("li");
  row.append(gameBand(module, () => openGameHistory(module.kind), String(rating), t("auth.statRecord", { wins, losses })));
  return row;
}

/** A rating in the menu of the player. */
function menuRating(module: GameModule): HTMLElement {
  const cell = document.createElement("span");
  cell.dataset.kind = module.kind;
  const [name, rating] = [posterTitle(module), String(statsIn(module.kind).rating)].map((text, i) => {
    const part = document.createElement(i ? "strong" : "span");
    part.textContent = text;
    return part;
  });
  rating.className = "poster-title";
  cell.append(name, " ", rating);
  return cell;
}

/** The results in every game, for the page "My games" and for the menu. */
export function renderPlayerStats(): void {
  const next = JSON.stringify([getLocale(), state.ratings]);
  if (next === shown) return;
  shown = next;
  document.getElementById("userStatsRows")?.replaceChildren(...modules.map(statsRow));
  document.getElementById("menuRatings")?.replaceChildren(...modules.map(menuRating));
  renderHistory(); // the rating of the chosen game
}
