// The moves of the player.

import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import type { UnoCommand } from "../../../wsproto/messages.gen";
import type { DropRules } from "../../dragDrop";
import { showError, showWarning } from "../../notifications";
import { sendMessage } from "../../socket";
import { state } from "../../state";
import { canMove, cardProblem, isBlack } from "./rules";
import { setUno } from "./setUno";

const myMove = () => canMove(state.gameState, state.playerId);

function send(message: UnoCommand, shown: { card?: CardCode; color?: string } = {}): void {
  if (!sendMessage(message)) {
    showError(t("game.play.notConnected"));
    return;
  }
  setUno({ sent: shown, choosing: null });
}

/** Plays the card. A black one is only laid on the table: it needs a color. */
export function playCard(card: CardCode): void {
  const game = state.gameState;
  if (!myMove() || !game.hand.includes(card)) return;
  const problem = cardProblem(card, game);
  if (problem) {
    showWarning(t(problem));
    return;
  }
  if (isBlack(card)) setUno({ choosing: card });
  else send({ type: "uno_play", card }, { card });
}

export function chooseColor(color: string): void {
  const { choosing } = state.gameState.uno;
  if (choosing && myMove()) send({ type: "uno_play", card: choosing, color }, { card: choosing, color });
}

/** Takes the black card back into the hand. */
export function takeBack(): void {
  if (state.gameState.uno.choosing) setUno({ choosing: null });
}

export function drawCard(): void {
  const { drawnCard, choosing } = state.gameState.uno;
  if (myMove() && !drawnCard && !choosing) send({ type: "uno_draw" });
}

export function keepCard(): void {
  if (myMove() && state.gameState.uno.drawnCard) send({ type: "uno_pass" });
}

/** The server has refused the move: the card goes back, and another move can be made. */
export function moveRefused(): void {
  const { sent, choosing } = state.gameState.uno;
  if (sent || choosing) setUno({ sent: null, choosing: null });
}

export const dropRules: DropRules = {
  dropProblem(card) {
    const game = state.gameState;
    if (game.finished) return t("drag.gameFinished");
    if (!myMove()) return t("drag.notYourTurn");
    if (!game.hand.includes(card)) return t("drag.noCard");
    const problem = cardProblem(card, game);
    return problem && t(problem);
  },
  drop: (card) => playCard(card),
  staysOnTable: (card) => [state.gameState.uno.choosing, state.gameState.uno.sent?.card].includes(card),
  takeBack,
};
