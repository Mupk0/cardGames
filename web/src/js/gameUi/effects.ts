// Short effects that mark the moments of a game. None of them runs if the player has turned
// them off or the system asks for less motion.

import { t } from "../../i18n/i18n";
import { createSuitElement, getSuitColor } from "../cards";
import { setText } from "../dom";
import { effectsAllowed } from "../effectsSetting";

const TRUMP_MS = 1500;
const SALUTE_PIECES = 40;
const COUNT_MS = 900;

function suitElement(suit: string, className: string): HTMLElement {
  return createSuitElement("span", `${className} ${className}--${getSuitColor(suit)}`, suit);
}

/** Shows the trump suit in the middle of the table for a moment. Screen readers find it next to the deck. */
export function announceTrump(suit: string, delay: number): void {
  hideTrumpCall();
  if (!effectsAllowed()) return;
  const call = document.createElement("div");
  call.className = "trump-call";
  call.setAttribute("aria-hidden", "true");
  const label = document.createElement("span");
  label.textContent = t("game.labelTrumpSuit");
  call.append(suitElement(suit, "trump-call__suit"), label);
  document.getElementById("tableCardsContainer")?.append(call);
  call.animate(
    { opacity: [0, 1, 1, 0], scale: ["0.5", "1", "1", "1.15"], offset: [0, 0.2, 0.75, 1] },
    { duration: TRUMP_MS, delay, easing: "ease-out", fill: "both" }
  ).onfinish = () => call.remove();
}

/** Also call as soon as there are cards on the table: the picture must not cover them. */
export function hideTrumpCall(): void {
  document.querySelector(".trump-call")?.remove();
}

/** Suits fly out from behind the picture on the poster of the result and fall down. */
export function salute(): void {
  const poster = document.querySelector(".game-result__poster");
  if (!poster || !effectsAllowed()) return;
  endSalute();
  const box = document.createElement("div");
  box.className = "salute";
  box.setAttribute("aria-hidden", "true");
  poster.prepend(box); // behind the title and the picture
  const { width, height } = box.getBoundingClientRect();

  const flights = Array.from({ length: SALUTE_PIECES }, (_, i) => {
    const piece = suitElement("SHDC"[i % 4], "salute__piece");
    box.append(piece);
    // Evenly around, a little out of order; farther to the sides than up, as the screen is
    const angle = ((i + Math.random()) / SALUTE_PIECES) * 2 * Math.PI;
    const force = 0.6 + Math.random() * 0.4;
    const x = Math.cos(angle) * force * width * 0.48;
    const y = Math.sin(angle) * force * height * 0.45;
    const turn = (Math.random() - 0.5) * 720;
    return piece.animate(
      [
        { translate: "0 0", rotate: "0deg", scale: "0.3", opacity: 1, easing: "cubic-bezier(0.1, 0.8, 0.4, 1)" },
        { translate: `${x}px ${y}px`, rotate: `${turn * 0.6}deg`, scale: "1", opacity: 1, offset: 0.4, easing: "ease-in" },
        { translate: `${x * 1.1}px ${y + height * 0.35}px`, rotate: `${turn}deg`, scale: "0.9", opacity: 0 },
      ],
      { duration: 1800 + Math.random() * 900, fill: "both" }
    ).finished;
  });
  // Rejected if the salute is ended earlier
  Promise.all(flights).then(() => box.remove(), () => {});
}

export function endSalute(): void {
  document.querySelector(".salute")?.remove();
}

/** The number to show when `elapsed` ms of the counting have passed: fast first, then slower. */
export function countAt(from: number, to: number, elapsed: number): number {
  const left = 1 - Math.min(1, Math.max(0, elapsed / COUNT_MS));
  return Math.round(to - (to - from) * left ** 3);
}

/** Counts the number in the element up to its new value. Stops as soon as `isCurrent` is false. */
export function countUp(id: string, from: number, to: number, isCurrent: () => boolean): void {
  if (!effectsAllowed()) return setText(id, String(to));
  // Screen readers wait for the final number
  const region = document.getElementById(id)?.closest('[role="status"]');
  region?.setAttribute("aria-busy", "true");
  const start = performance.now();
  const step = (now: number) => {
    const running = isCurrent() && now - start < COUNT_MS;
    if (isCurrent()) setText(id, String(countAt(from, to, now - start)));
    if (running) requestAnimationFrame(step);
    else region?.removeAttribute("aria-busy");
  };
  step(start);
}
