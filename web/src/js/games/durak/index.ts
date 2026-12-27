import { cardLabel } from "../../gameUi/cardKeyboard";
import { state } from "../../state";
import type { GameModule } from "../module";
import { timeBeatenCards } from "./beatenCards";
import { drop, dropProblem, staysOnTable, takeBack } from "./drop";
import { applyDurakState } from "./message";
import { missedMoveText } from "./missedMove";
import { endTurn, pickUp } from "./moves";
import { moveNews } from "./news";
import { renderDurak } from "./render";
import { forgetSentMoves, movesOnTheWay, withSentMoves } from "./sentMoves";

export const durak: GameModule = {
  kind: "durak",
  applyState: (before, data) => {
    const next = {
      ...before,
      hand: data.hand ?? before.hand,
      finished: data.finished ?? before.finished,
      durak: applyDurakState(before.durak, data),
    };
    const sameGame = !data.game_id || data.game_id === before.gameId;
    const { hand, durak } = withSentMoves(next, sameGame ? movesOnTheWay(before) : [], state.playerId);
    return { hand, durak };
  },
  stateChanged: timeBeatenCards,
  moveRefused: forgetSentMoves,
  render: renderDurak,
  news: moveNews,
  missedMoveText: (message, spoken) =>
    spoken ? missedMoveText(message, (card) => cardLabel(card, state.gameState.durak.trumpSuit)) : missedMoveText(message),
  dropProblem,
  drop,
  staysOnTable,
  takeBack,
  buttons: { endTurnBtn: () => void endTurn(), pickUpBtn: () => void pickUp() },
};
