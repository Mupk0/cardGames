// A player who runs out of time is told what the game has done for them, and how close the defeat is.

import { t } from "../../i18n/i18n";
import { formatCardValue, getSuitSymbol, parseCard, TEXT_STYLE } from "../cards";
import { showWarning } from "../notifications";
import { state } from "../state";

/** Long enough to be read by a player who has just looked back at the game */
const DURATION_MS = 8000;

export interface TurnMissedMessage {
  action?: string;
  cards?: string[];
}

/** The warning about turns missed in a row, "" if there are none. */
export function missedTurnsText(missed: number, max: number): string {
  if (missed <= 0 || max <= 0) return "";
  return missed >= max - 1 ? t("game.missed.last") : t("game.missed.count", { n: missed, max });
}

/** What the server has done instead of the player. */
export function missedMoveText({ action, cards = [] }: TurnMissedMessage): string {
  switch (action) {
    case "attack": {
      const names = cards.map((card) => {
        const { value, suit } = parseCard(card);
        return formatCardValue(value) + getSuitSymbol(suit) + TEXT_STYLE;
      });
      return t("game.missed.attack", { cards: names.join(", ") });
    }
    case "pickup":
      return t("game.missed.pickup");
    case "end_round":
      return t("game.missed.endRound");
    default:
      return t("game.missed.other");
  }
}

/** The message follows the game_state with the number of missed turns. */
export function handleTurnMissed(message: TurnMissedMessage): void {
  const { missedTurns, maxMissedTurns } = state.gameState;
  showWarning(`${missedMoveText(message)} ${missedTurnsText(missedTurns, maxMissedTurns)}`.trim(), DURATION_MS);
}
