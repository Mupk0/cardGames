// Cards that the player drops on the table: an attack anywhere, a defence on the card that it beats.

import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { state } from "../../state";
import { playCard } from "./moves";
import { attackContext, attackProblem, canBeat, getPlayerTurnFlags } from "./rules";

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
}
