import { figure } from "../../cardArt";
import { createCardElement } from "../../cards";
import { cardLabel } from "../../gameUi/cardKeyboard";
import { state } from "../../state";
import { GAME_TIME, type GameModule } from "../module";
import { timeBeatenCards } from "./beatenCards";
import { drop, dropProblem, staysOnTable, takeBack } from "./drop";
import { applyDurakState } from "./message";
import { missedMoveText } from "./missedMove";
import { endTurn, pickUp } from "./moves";
import { moveNews } from "./news";
import { renderDurak } from "./render";
import { forgetSentMoves, movesOnTheWay, withSentMoves } from "./sentMoves";
import type { DurakMessage } from "./state";

export const durak: GameModule = {
  kind: "durak",
  name: "durak.name",
  slogan: "durak.slogan",
  drawing: () => figure("K"),
  shareText: "invite.shareText",
  fan: ["JS", "QH", "KC", "AD"],
  createCard: (card) => createCardElement(card),
  watchNote: "watch.about",
  messages: ["game_state", "watch_state"],
  applyState: (before, data: DurakMessage) => {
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
  dropRules: { dropProblem, drop, staysOnTable, takeBack },
  buttons: [
    { id: "endTurnBtn", label: "game.endTurnBtn", move: () => void endTurn() },
    { id: "pickUpBtn", label: "game.pickUpBtn", move: () => void pickUp() },
  ],
  info: [
    { id: "trumpSuit", label: "game.labelTrumpSuit" },
    { id: "round", label: "game.labelRound" },
    GAME_TIME,
    { id: "deckSize", label: "game.labelDeck" },
    { id: "attacker", label: "game.labelAttacker" },
    { id: "defender", label: "game.labelDefender" },
  ],
  rules: ["goal", "cards", "attack", "defend", "throwIn", "beaten", "draw", "time", "rating", "controls"].map((name) => `rules.${name}`),
  rulePictures: {
    "rules.cards": { cards: ["6H", "10H", "QH", "AH"] },
    "rules.attack": { cards: ["7S", "7D"] },
  },
  finishReasons: {
    cards: { won: "game.result.wonCards", lost: "game.result.lostCards", draw: "game.result.drawCards" },
  },
  result: { won: () => figure("Q"), lost: () => figure("J"), lostTitle: "durak.lostTitle" },
};
