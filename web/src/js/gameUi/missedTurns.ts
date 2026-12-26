// A player who runs out of time is told what the game has done for them, and how close the defeat is.

import type { Incoming } from "../../gameTypes";
import { t } from "../../i18n/i18n";
import { speak } from "../accessibility";
import { formatCardValue, getSuitSymbol, parseCard, TEXT_STYLE } from "../cards";
import { showWarning } from "../notifications";
import { state } from "../state";
import type { TurnMissedMessage } from "../../wsproto/messages.gen";
import { cardLabel } from "./cardKeyboard";

/** Long enough to be read by a player who has just looked back at the game */
const DURATION_MS = 8000;

/** The warning about turns missed in a row, "" if there are none. */
export function missedTurnsText(missed: number, max: number): string {
  if (missed <= 0 || max <= 0) return "";
  return missed >= max - 1 ? t("game.missed.last") : t("game.missed.count", { n: missed, max });
}

function shortName(card: string): string {
  const { value, suit } = parseCard(card);
  return formatCardValue(value) + getSuitSymbol(suit) + TEXT_STYLE;
}

/** What the server has done instead of the player. */
export function missedMoveText({ action, cards = [] }: Incoming<TurnMissedMessage>, cardName = shortName): string {
  switch (action) {
    case "attack": {
      return t("game.missed.attack", { cards: cards.map((card) => cardName(card)).join(", ") });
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
export function handleTurnMissed(message: Incoming<TurnMissedMessage>): void {
  const { missedTurns, maxMissedTurns, trumpSuit } = state.gameState;
  const warning = missedTurnsText(missedTurns, maxMissedTurns);
  showWarning(`${missedMoveText(message)} ${warning}`.trim(), DURATION_MS);
  speak(`${missedMoveText(message, (card) => cardLabel(card, trumpSuit))} ${warning}`);
}
