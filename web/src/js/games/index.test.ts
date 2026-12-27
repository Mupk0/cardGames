import { beforeEach, describe, expect, it, vi } from "vitest";
import en from "../../locales/en.json";
import ru from "../../locales/ru.json";
import { applyGameState } from "../gameMessage";
import { emptyGameState, resetState, setGame, setState } from "../state";
import { chosenModule, currentModule, moduleOfMessage } from ".";
import { durak } from "./durak";

vi.mock("../accessibility", () => ({ announce: vi.fn(), speak: vi.fn() }));

describe("games", () => {
  beforeEach(resetState);

  it("finds the game by its messages", () => {
    expect(moduleOfMessage("game_state")).toBe(durak);
    expect(moduleOfMessage("watch_state")).toBe(durak);
    expect(moduleOfMessage("lobby_update")).toBeUndefined();
    const other = { ...emptyGameState(), kind: "other" };
    expect(applyGameState(other, { type: "game_state", game_id: "g1" }, 0).kind).toBe("durak");
  });

  it("takes Durak for a game that this page does not know", () => {
    setGame({ kind: "chess" });
    setState({ chosenKind: "chess" });
    expect([currentModule(), chosenModule()]).toEqual([durak, durak]);
  });

  it.each([durak])("has the texts of $kind in both languages", ({ buttons, info, rules, finishReasons }) => {
    const keys = [
      ...buttons.map((b) => b.label),
      ...info.map((row) => row.label),
      ...rules.flatMap((name) => [`${name}.title`, `${name}.text`]),
      ...Object.values(finishReasons).flatMap((texts) => Object.values(texts)),
      ...Object.keys(finishReasons).map((reason) => `history.reason.${reason}`),
    ];
    for (const messages of [en, ru]) expect(keys.filter((key) => !(key in messages))).toEqual([]);
  });
});
