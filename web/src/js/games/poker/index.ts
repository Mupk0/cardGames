import { t } from "../../../i18n/i18n";
import { aceSign } from "../../cardArt";
import { createCardElement } from "../../cards";
import { state } from "../../state";
import { GAME_TIME, type GameModule } from "../module";
import { applyPokerState } from "./message";
import { call, cancelRaise, check, fold, moveRefused, raise, startRaise } from "./moves";
import { moveNews } from "./news";
import { renderPoker } from "./render";
import { hideShowdown, showdownMs, timeShowdown } from "./showdown";
import type { PokerMessage } from "./state";

export const poker: GameModule = {
  kind: "poker",
  name: "poker.name",
  slogan: "poker.slogan",
  drawing: () => aceSign("S"),
  shareText: "poker.shareText",
  fan: ["10S", "JS", "QS", "KS", "AS"],
  createCard: (card) => createCardElement(card),
  watchNote: "poker.watch.about",
  messages: ["poker_state", "poker_watch_state"],
  applyState: (before, data: PokerMessage) => ({ hand: data.hand ?? before.hand, poker: applyPokerState(before, data) }),
  stateChanged: timeShowdown,
  moveRefused,
  render: renderPoker,
  news: moveNews,
  missedMoveText: ({ action }) => t(action === "check" || action === "fold" ? `poker.missed.${action}` : "game.missed.other"),
  buttons: [
    { id: "pokerFoldBtn", label: "poker.foldBtn", move: fold },
    { id: "pokerCheckBtn", label: "poker.checkBtn", move: check },
    { id: "pokerCallBtn", label: "poker.callBtn", move: call },
    { id: "pokerRaiseBtn", label: "poker.raiseBtn", move: startRaise, stays: true },
    { id: "pokerBackBtn", label: "poker.backBtn", move: cancelRaise, stays: true },
    { id: "pokerBetBtn", label: "poker.raiseBtn", move: raise },
    { id: "pokerNextBtn", label: "poker.nextBtn", move: hideShowdown },
  ],
  info: [
    { id: "pokerNumber", label: "poker.labelHand" },
    { id: "pokerBlinds", label: "poker.labelBlinds" },
    { id: "pokerDealer", label: "poker.labelDealer" },
    GAME_TIME,
  ],
  rules: ["goal", "hand", "moves", "raise", "combinations", "blinds", "time", "rating"].map((name) => `poker.rules.${name}`),
  rulePictures: { "poker.rules.hand": { cards: ["KD", "8C", "3S", "JH", "AS"] } },
  finishReasons: {
    chips: { won: "poker.result.won", lost: "poker.result.lost", watched: "poker.watch.result" },
  },
  result: { won: ["10S", "JS", "QS", "KS", "AS"], lost: ["7D", "2C"], lostTitle: "poker.lostTitle" },
  lastLookMs: () => showdownMs(state.gameState.poker, true),
};
