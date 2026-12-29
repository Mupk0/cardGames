import type { GamePlayer } from "../../gameTypes";
import { t } from "../../i18n/i18n";

/** Shows the rating next to the name; nothing for the bot, which has none. */
export function fillRating(el: HTMLElement, rating: GamePlayer["rating"]): void {
  if (!rating) return el.replaceChildren();
  const label = document.createElement("span");
  label.className = "visually-hidden";
  label.textContent = `${t("auth.statRating")} `;
  el.replaceChildren(label, String(rating));
}
