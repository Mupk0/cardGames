// Cards that the player drops on the table: an attack anywhere, a defence on the card that it beats.

import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { isConnected } from "../../socket";
import { state } from "../../state";
import { playCard } from "./moves";
import { attackContext, attackProblem, canBeat, getPlayerTurnFlags } from "./rules";
import { setDurak } from "./setDurak";

export function dropProblem(card: CardCode, attackCard: string | null): string | null {
  const { finished, hand, durak } = state.gameState;
  const { isMyAttackTurn, isMyDefendTurn, canThrowIn } = getPlayerTurnFlags(state.gameState, state.playerId);
  if (attackCard !== null && !isMyDefendTurn) return t("drag.notYourTurnDefend");
  if (!isMyAttackTurn && !isMyDefendTurn && !canThrowIn) return t("drag.notYourTurn");
  if (finished) return t("drag.gameFinished");
  if (!hand.includes(card)) return t("drag.noCard");
  if (isMyDefendTurn) {
    if (attackCard === null) return t("drag.dropOnAttack");
    if (durak.tableCards[attackCard]) return t("drag.alreadyDefended");
    return canBeat(attackCard, card, durak.trumpSuit) ? null : t("drag.cannotBeat");
  }
  const problem = attackProblem(card, attackContext(state.gameState));
  return problem && t(problem.key, problem.params);
}

export function drop(card: CardCode, attackCard: string | null): void {
  void playCard(card, attackCard);
  // Without a connection the card stays in the hand
  if (attackCard !== null && isConnected()) showDefence(attackCard, card);
}

/** Show the defending card on the table before the server confirms the move. */
export function showDefence(attackCard: CardCode, card: CardCode) {
    const { hand, durak: { tableCards } } = state.gameState;
    // If the card has left the hand, the server has already answered: its state is newer than ours
    if (!hand.includes(card) || tableCards[attackCard] !== "") {
        return;
    }
    setDurak({ tableCards: { ...tableCards, [attackCard]: card } }, { hand: hand.filter((c) => c !== card) });
}
