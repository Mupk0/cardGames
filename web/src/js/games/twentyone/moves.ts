// The moves of the player.

import { t } from "../../../i18n/i18n";
import { showError } from "../../notifications";
import { sendMessage } from "../../socket";
import { batch, state } from "../../state";
import { hideFinishedDeal } from "./finishedDeal";
import { setTwentyOne } from "./setTwentyOne";

function move(type: "take_card" | "stand"): void {
  const { finished, currentPlayer, twentyOne } = state.gameState;
  // A second press must not take another card before the first one has been seen
  if (finished || currentPlayer !== state.playerId || twentyOne.moveSent) return;
  if (!sendMessage({ type })) {
    showError(t("game.play.notConnected"));
    return;
  }
  batch(() => {
    setTwentyOne({ moveSent: true });
    hideFinishedDeal();
  });
}

export const takeCard = () => move("take_card");
export const stand = () => move("stand");

/** The server has refused the move: another one can be made. */
export function moveRefused(): void {
  if (state.gameState.twentyOne.moveSent) setTwentyOne({ moveSent: false });
}
