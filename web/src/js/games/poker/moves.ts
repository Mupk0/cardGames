// The moves of the player.

import { t } from "../../../i18n/i18n";
import type { ClientMessage } from "../../../wsproto/messages.gen";
import { showError } from "../../notifications";
import { sendMessage } from "../../socket";
import { state } from "../../state";
import { canMove, clampBet } from "./bets";
import { setPoker } from "./setPoker";

const myMove = () => canMove(state.gameState, state.playerId);

function send(message: ClientMessage): void {
  if (!sendMessage(message)) {
    showError(t("game.play.notConnected"));
    return;
  }
  setPoker({ moveSent: true, raising: null });
}

export function fold(): void {
  if (myMove() && state.gameState.poker.toCall > 0) send({ type: "poker_fold" });
}

export function check(): void {
  if (myMove() && state.gameState.poker.toCall === 0) send({ type: "poker_check" });
}

export function call(): void {
  if (myMove() && state.gameState.poker.toCall > 0) send({ type: "poker_call" });
}

/** Begins to choose the bet. If only one is possible, the button has said it already. */
export function startRaise(): void {
  const { raiseMin, raiseMax } = state.gameState.poker;
  if (!myMove() || raiseMax === 0) return;
  if (raiseMin >= raiseMax) send({ type: "poker_raise", amount: raiseMax });
  else setPoker({ raising: raiseMin });
}

export function chooseBet(bet: number): void {
  const { poker } = state.gameState;
  if (myMove() && poker.raising !== null) setPoker({ raising: clampBet(Math.round(bet), poker) });
}

export function cancelRaise(): void {
  if (state.gameState.poker.raising !== null) setPoker({ raising: null });
}

export function raise(): void {
  const { raising } = state.gameState.poker;
  if (myMove() && raising !== null) send({ type: "poker_raise", amount: raising });
}

/** The server has refused the move: another one can be made. */
export function moveRefused(): void {
  if (state.gameState.poker.moveSent) setPoker({ moveSent: false });
}
