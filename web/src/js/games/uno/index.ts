import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { GAME_TIME, type GameModule } from "../module";
import { createUnoCard, unoCardLabel } from "./card";
import { applyUnoState } from "./message";
import { drawCard, dropRules, keepCard, moveRefused, takeBack } from "./moves";
import { moveNews } from "./news";
import { renderUno } from "./render";
import type { UnoMessage } from "./state";

export const uno: GameModule = {
  kind: "uno",
  name: "uno.name",
  slogan: "uno.slogan",
  shareText: "uno.shareText",
  fan: ["R7a", "Y2a", "Wa"],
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
    { id: "unoCancelBtn", label: "uno.cancelBtn", move: takeBack },
  ],
  info: [{ id: "unoColor", label: "uno.labelColor" }, GAME_TIME, { id: "deckSize", label: "game.labelDeck" }],
  rules: ["goal", "cards", "actions", "black", "draw", "time", "rating"].map((name) => `uno.rules.${name}`),
  rulePictures: { "uno.rules.cards": { cards: ["B3a", "B8a", "G8a"] } },
  finishReasons: {
    cards: { won: "uno.result.won", lost: "uno.result.lost", draw: "uno.result.draw", watched: "uno.watch.result" },
  },
  result: { won: ["Wa"], lost: ["R4a", "G8a", "B1a", "Y6a", "R9a"], lostTitle: "uno.lostTitle" },
};
