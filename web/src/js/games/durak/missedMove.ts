import type { Incoming } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import type { TurnMissedMessage } from "../../../wsproto/messages.gen";
import { formatCardValue, getSuitSymbol, parseCard, TEXT_STYLE } from "../../cards";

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
    case "defend":
      return t("game.missed.defend", { cards: cards.map((card) => cardName(card)).join(", ") });
    case "pickup":
      return t("game.missed.pickup");
    case "end_round":
      return t("game.missed.endRound");
    default:
      return t("game.missed.other");
  }
}
