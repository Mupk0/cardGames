import { beforeEach, describe, expect, it, vi } from "vitest";
import en from "../../locales/en.json";
import ru from "../../locales/ru.json";
import { applyGameState } from "../gameMessage";
import { emptyGameState, resetState, setGame, setState } from "../state";
import { chosenModule, currentModule, moduleOfMessage, modules } from ".";
import { durak } from "./durak";
import { poker } from "./poker";
import { twentyOne } from "./twentyone";
import { uno } from "./uno";

vi.mock("../accessibility", () => ({ announce: vi.fn(), speak: vi.fn() }));

describe("games", () => {
  beforeEach(resetState);

  it("finds the game by its messages", () => {
    expect(moduleOfMessage("game_state")).toBe(durak);
    expect(moduleOfMessage("watch_state")).toBe(durak);
    expect(moduleOfMessage("twenty_one_state")).toBe(twentyOne);
    expect(moduleOfMessage("twenty_one_watch_state")).toBe(twentyOne);
    expect(moduleOfMessage("uno_state")).toBe(uno);
    expect(moduleOfMessage("uno_watch_state")).toBe(uno);
    expect(moduleOfMessage("poker_state")).toBe(poker);
    expect(moduleOfMessage("poker_watch_state")).toBe(poker);
    expect(moduleOfMessage("lobby_update")).toBeUndefined();
    const other = { ...emptyGameState(), kind: "other" };
    expect(applyGameState(other, { type: "game_state", game_id: "g1" }, 0).kind).toBe("durak");
  });

  it("takes Durak for a game that this page does not know", () => {
    setGame({ kind: "chess" });
    setState({ chosenKind: "chess" });
    expect([currentModule(), chosenModule()]).toEqual([durak, durak]);
  });

  it.each(modules)("has the texts of $kind in both languages", ({ name, shareText, watchNote, buttons, info, rules, finishReasons }) => {
    const keys = [
      name,
      shareText,
      watchNote,
      ...buttons.map((b) => b.label),
      ...info.map((row) => row.label),
      ...rules.flatMap((name) => [`${name}.title`, `${name}.text`]),
      ...Object.values(finishReasons).flatMap((texts) => Object.values(texts)),
      ...Object.keys(finishReasons).map((reason) => `history.reason.${reason}`),
    ];
    for (const messages of [en, ru]) expect(keys.filter((key) => !(key in messages))).toEqual([]);
  });
});
