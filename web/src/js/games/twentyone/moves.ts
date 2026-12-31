// The moves of the player.

import { t } from "../../../i18n/i18n";
import type { TwentyOneCommand } from "../../../wsproto/messages.gen";
import { showError } from "../../notifications";
import { sendMessage } from "../../socket";
import { state } from "../../state";
import { setTwentyOne } from "./setTwentyOne";

function move(type: TwentyOneCommand["type"]): void {
  const { finished, currentPlayer, twentyOne } = state.gameState;
  // The cards of the next deal are not on the screen yet while the last one is. A second press must not take another card before the first one has been seen
  if (finished || currentPlayer !== state.playerId || twentyOne.moveSent || twentyOne.shownDeal) return;
  if (!sendMessage({ type })) {
    showError(t("game.play.notConnected"));
    return;
  }
  setTwentyOne({ moveSent: true });
}

export const takeCard = () => move("take_card");
export const stand = () => move("stand");

/** The server has refused the move: another one can be made. */
export function moveRefused(): void {
  if (state.gameState.twentyOne.moveSent) setTwentyOne({ moveSent: false });
}
