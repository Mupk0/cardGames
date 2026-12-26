import { t } from "../../i18n/i18n";

/** The warning about turns missed in a row, "" if there are none. */
export function missedTurnsText(missed: number, max: number): string {
  if (missed <= 0 || max <= 0) return "";
  return missed >= max - 1 ? t("game.missed.last") : t("game.missed.count", { n: missed, max });
}
