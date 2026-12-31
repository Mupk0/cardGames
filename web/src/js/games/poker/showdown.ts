// The server sends the end of a hand together with the next one. A showdown stays on the screen for a while: both hands
// are opened, then the cards of the board that nobody has seen come one after another, and then it is said who has won.
// The time of the turn is running, so the player can go on earlier.

import { playCard } from "../../sound";
import { state } from "../../state";
import { setPoker } from "./setPoker";
import type { FinishedPokerHand, PokerState } from "./state";

/** Before the flop, the turn, the river and the result */
export const OPEN_MS = 1000;
/** How long the result is on the table. The bot waits for about the end of it: see newsDelay on the server. */
export const RESULT_MS = 4500;

const FLOP = 3;

let timer: ReturnType<typeof setTimeout> | undefined;
/** What the timer is for */
let timed: { hand: FinishedPokerHand | null; opened: number; settled: boolean } = { hand: null, opened: 0, settled: false };

type Progress = Pick<PokerState, "showdowns" | "opened" | "settled">;

/** What is shown next; null if it is the end of the game, which stays. */
export function nextStep({ showdowns, opened, settled }: Progress, finished: boolean): Progress | null {
  const [hand, ...rest] = showdowns;
  if (!hand) return null;
  if (settled) return finished && rest.length === 0 ? null : { showdowns: rest, opened: 0, settled: false };
  if (opened >= hand.board.length) return { showdowns, opened, settled: true };
  return { showdowns, opened: opened < FLOP ? FLOP : opened + 1, settled: false };
}

const stepMs = ({ settled }: Progress) => (settled ? RESULT_MS : OPEN_MS);

/** How long it takes until all of it has been shown. */
export function showdownMs(progress: Progress, finished: boolean): number {
  let ms = 0;
  for (let step: Progress | null = progress; step && step.showdowns.length > 0; step = nextStep(step, finished)) ms += stepMs(step);
  return ms;
}

function goOn(): void {
  const { finished, poker } = state.gameState;
  const next = nextStep(poker, finished);
  if (!next) return;
  if (next.opened > poker.opened) playCard("slide");
  setPoker(next);
  timeShowdown();
}

/** Shows the next hand, if the result of this one can be seen. */
export function hideShowdown(): void {
  if (state.gameState.poker.settled) goOn();
}

/** Call after a change of the game: a hand that has just ended goes through its steps in time. */
export function timeShowdown(): void {
  const { finished, poker } = state.gameState;
  const { opened, settled } = poker;
  const hand = poker.showdowns[0] ?? null;
  if (hand === timed.hand && opened === timed.opened && settled === timed.settled) return;
  clearTimeout(timer);
  timed = { hand, opened, settled };
  if (hand && nextStep(poker, finished)) timer = setTimeout(goOn, stepMs(poker));
}
