import { afterEach, beforeEach, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ handleError: vi.fn(), showWarning: vi.fn(), showInfo: vi.fn() }));
vi.mock("./errorHandler", () => ({
  handleError: mocks.handleError,
  ErrorCategory: { NETWORK: "network" },
  ErrorSeverity: { HIGH: "high", MEDIUM: "medium" },
}));
vi.mock("./notifications", () => ({ showWarning: mocks.showWarning, showInfo: mocks.showInfo }));

import { resetRetryState, retryConnection } from "./websocketRetry";

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
});
afterEach(() => {
  resetRetryState();
  vi.useRealTimers();
});

it("tells the player once that there is no connection, but goes on trying", () => {
  const onFailure = vi.fn();
  const connect = vi.fn(() => retryConnection(connect, undefined, onFailure)); // the server is down
  retryConnection(connect, undefined, onFailure);

  vi.advanceTimersByTime(4 * 60_000);
  expect(onFailure).toHaveBeenCalledTimes(1);
  expect(mocks.handleError).toHaveBeenCalledTimes(1);
  const attempts = connect.mock.calls.length;
  expect(attempts).toBeGreaterThan(10);
  const notices = mocks.showWarning.mock.calls.length;

  vi.advanceTimersByTime(10 * 60_000);
  expect(connect.mock.calls.length - attempts).toBe(20); // every 30 seconds
  expect(onFailure).toHaveBeenCalledTimes(1);
  expect(mocks.showWarning).toHaveBeenCalledTimes(notices);

  resetRetryState(); // e.g. logged out
  vi.advanceTimersByTime(60_000);
  expect(connect.mock.calls.length - attempts).toBe(20);
});
