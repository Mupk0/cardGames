import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { GAME_ID, GAME_TIME, type GameModule, STATUS } from "../module";
import { createUnoCard, unoCardLabel } from "./card";
import { applyUnoState } from "./message";
import { drawCard, dropRules, keepCard, moveRefused } from "./moves";
import { moveNews } from "./news";
import { renderUno } from "./render";
import type { UnoMessage } from "./state";

export const uno: GameModule = {
  kind: "uno",
  name: "uno.name",
  shareText: "uno.shareText",
  fan: ["R7a", "YSa", "G2a", "Wa"],
  createCard: createUnoCard,
  watchNote: "watch.about",
  messages: ["uno_state", "uno_watch_state"],
  applyState: (before, data: UnoMessage) => ({ hand: data.hand ?? before.hand, uno: applyUnoState(before, data) }),
  stateChanged: () => {},
  moveRefused,
  render: renderUno,
  news: moveNews,
  missedMoveText: ({ action, cards }) => {
    if (action === "draw") return t("uno.missed.draw", { cards: (cards ?? []).map((card: CardCode) => unoCardLabel(card)).join(", ") });
    return t(action === "pass" ? "uno.missed.pass" : "game.missed.other");
  },
  dropRules,
  buttons: [
    { id: "drawCardBtn", label: "uno.drawBtn", move: drawCard },
    { id: "keepCardBtn", label: "uno.keepBtn", move: keepCard },
  ],
  info: [STATUS, { id: "unoColor", label: "uno.labelColor" }, GAME_TIME, { id: "deckSize", label: "game.labelDeck" }, GAME_ID],
  rules: ["goal", "cards", "actions", "black", "draw", "time", "rating"].map((name) => `uno.rules.${name}`),
  finishReasons: {
    cards: { won: "uno.result.won", lost: "uno.result.lost", draw: "uno.result.draw", watched: "uno.watch.result" },
  },
};
