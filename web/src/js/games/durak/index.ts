import { cardLabel } from "../../gameUi/cardKeyboard";
import { state } from "../../state";
import type { GameModule } from "../module";
import { timeBeatenCards } from "./beatenCards";
import { drop, dropProblem } from "./drop";
import { applyDurakState } from "./message";
import { missedMoveText } from "./missedMove";
import { endTurn, pickUp } from "./moves";
import { moveNews } from "./news";
import { renderDurak } from "./render";

export const durak: GameModule = {
  applyState: (before, data) => ({ durak: applyDurakState(before.durak, data) }),
  stateChanged: timeBeatenCards,
  render: renderDurak,
  news: moveNews,
  missedMoveText: (message, spoken) =>
    spoken ? missedMoveText(message, (card) => cardLabel(card, state.gameState.durak.trumpSuit)) : missedMoveText(message),
  dropProblem,
  drop,
  buttons: { endTurnBtn: () => void endTurn(), pickUpBtn: () => void pickUp() },
};
