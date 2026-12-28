// The rating, the wins and the losses of the player. Every game has its own.

import type { Incoming } from "../gameTypes";
import { t } from "../i18n/i18n";
import type { UserInfoMessage } from "../wsproto/messages.gen";
import { setText } from "./dom";
import { shownModule } from "./games";
import { noteRating } from "./gameUi/gameResult";
import { setState, statsIn } from "./state";
import { log } from "./utils";

export function handleUserInfo({ data }: Incoming<UserInfoMessage>): void {
  if (!data) return;
  setState({ ratings: data.ratings ?? [] });
  noteRating();
  const { kind, name } = shownModule();
  const { wins, losses, rating } = statsIn(kind);
  log(t("journal.stats", { game: t(name), wins, losses, rating }));
}

/** Those of the game on the table, or of the one chosen in the lobby. */
export function renderPlayerStats(): void {
  const { kind, name } = shownModule();
  const { wins, losses, rating } = statsIn(kind);
  setText("userStatsGame", t(name));
  setText("userWins", String(wins));
  setText("userLosses", String(losses));
  setText("userRating", String(rating));
}
