import { t } from "../../../i18n/i18n";
import { createCardElement } from "../../cards";
import { GAME_ID, GAME_TIME, type GameModule, STATUS } from "../module";
import { hideFinishedDeal, timeFinishedDeal } from "./finishedDeal";
import { applyTwentyOneState } from "./message";
import { moveRefused, stand, takeCard } from "./moves";
import { moveNews } from "./news";
import { renderTwentyOne } from "./render";
import type { TwentyOneMessage } from "./state";

export const twentyOne: GameModule = {
  kind: "twenty_one",
  name: "twentyOne.name",
  shareText: "twentyOne.shareText",
  fan: ["7S", "7C", "7H"], // make 21
  createCard: (card) => createCardElement(card),
  watchNote: "twentyOne.watch.about",
  messages: ["twenty_one_state", "twenty_one_watch_state"],
  applyState: (before, data: TwentyOneMessage) => ({
    hand: data.hand ?? before.hand,
    twentyOne: applyTwentyOneState(before, data),
  }),
  stateChanged: timeFinishedDeal,
  moveRefused,
  render: renderTwentyOne,
  news: moveNews,
  missedMoveText: ({ action }) => t(action === "stand" ? "twentyOne.missed.stand" : "game.missed.other"),
  buttons: [
    { id: "takeCardBtn", label: "twentyOne.takeBtn", move: takeCard, stays: true },
    { id: "standBtn", label: "twentyOne.standBtn", move: stand },
    { id: "nextDealBtn", label: "twentyOne.nextBtn", move: hideFinishedDeal },
  ],
  info: [
    STATUS,
    { id: "dealNumber", label: "twentyOne.labelDeal" },
    { id: "dealerName", label: "twentyOne.labelDealer" },
    GAME_TIME,
    GAME_ID,
  ],
  rules: ["goal", "cards", "course", "end", "game", "time", "rating"].map((name) => `twentyOne.rules.${name}`),
  finishReasons: {
    deals: { won: "twentyOne.result.won", lost: "twentyOne.result.lost", watched: "twentyOne.watch.result" },
  },
  lastLookMs: 6500,
};
