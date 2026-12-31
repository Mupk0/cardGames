import { beforeEach, describe, expect, it, vi } from "vitest";
import { handleMessage } from "../js/messages";
import { modules } from "../js/games";
import { resetState, state } from "../js/state";
import { SERVER_MESSAGE_TYPES, type ServerMessage } from "./messages.gen";
import { decodeServerWebSocketFrame, encodeClientMessage } from "./index";

// That the types follow the schema is checked by cmd/wsgen, and the fields of the commands by internal/message.
// Here is what they cannot know: whether the client does something with every message of the server.

const handlers = vi.hoisted(() => ({
  handleBotOffer: vi.fn(),
  handleTurnMissed: vi.fn(),
  updateGameState: vi.fn(),
  handleInvite: vi.fn(),
  handleInviteClosed: vi.fn(),
  handleActiveGame: vi.fn(),
  handleError: vi.fn(),
  handleNewGame: vi.fn(),
  handleUserInfo: vi.fn(),
  handleRematch: vi.fn(),
  handleGames: vi.fn(),
  handleWatchState: vi.fn(),
}));

vi.mock("../js/bot", () => handlers);
vi.mock("../js/game", () => handlers);
vi.mock("../js/invite", () => handlers);
vi.mock("../js/lobby", () => handlers);
vi.mock("../js/playerStats", () => handlers);
vi.mock("../js/rematch", () => handlers);
vi.mock("../js/watch", () => handlers);
vi.mock("../js/accessibility", () => ({ announce: vi.fn(), speak: vi.fn() }));

/** A new message in the schema does not compile until it is added here. */
const handlerOf: Record<ServerMessage["type"], keyof typeof handlers | "lobby"> = {
  lobby_update: "lobby",
  invite: "handleInvite",
  invite_closed: "handleInviteClosed",
  rematch: "handleRematch",
  bot_offer: "handleBotOffer",
  new_game: "handleNewGame",
  game_state: "updateGameState",
  twenty_one_state: "updateGameState",
  uno_state: "updateGameState",
  poker_state: "updateGameState",
  turn_missed: "handleTurnMissed",
  error: "handleError",
  user_info: "handleUserInfo",
  active_game: "handleActiveGame",
  games: "handleGames",
  watch_state: "handleWatchState",
  twenty_one_watch_state: "handleWatchState",
  uno_watch_state: "handleWatchState",
  poker_watch_state: "handleWatchState",
};

/** Passes a message through the codec, as it comes from the connection. */
function receive(message: Record<string, unknown>): void {
  const frame = decodeServerWebSocketFrame(JSON.stringify(message));
  if (!frame.ok) throw new Error(frame.reason);
  expect(frame.data).toEqual(message);
  handleMessage(frame.data as unknown as ServerMessage);
}

describe("messages of the server", () => {
  beforeEach(() => {
    resetState();
    vi.clearAllMocks();
  });

  it.each(Object.values(SERVER_MESSAGE_TYPES))("%s reaches its handler and no other", (type) => {
    receive({ type, game_id: "g1", searching_by_kind: { uno: 2 } });
    const called = Object.entries(handlers).filter(([, handler]) => handler.mock.calls.length > 0).map(([name]) => name);
    expect(called).toEqual(handlerOf[type] === "lobby" ? [] : [handlerOf[type]]);
    expect(state.lobby).toEqual(handlerOf[type] === "lobby" ? { searching: { uno: 2 } } : null);
  });

  it("have a game for every state, for the players and for those who watch", () => {
    const states = Object.values(SERVER_MESSAGE_TYPES).filter((type) => type.endsWith("_state"));
    expect(modules.flatMap((m) => m.messages).sort()).toEqual([...states].sort());
    for (const { kind, messages } of modules) expect(messages.map((type) => type.endsWith("watch_state")), kind).toEqual([false, true]);
  });

  it("of an unknown type are ignored: the server may be newer", () => {
    receive({ type: "something_new" });
    for (const handler of Object.values(handlers)) expect(handler).not.toHaveBeenCalled();
  });
});

describe("commands of the client", () => {
  it("are sent as JSON without the fields that are not set", () => {
    expect(encodeClientMessage({ type: "play_card", card: "10H", attack_card: undefined })).toBe('{"type":"play_card","card":"10H"}');
  });
});
