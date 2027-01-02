// Short effects at the special moments of the games. What a moment is, the games know themselves: see moments.ts in their
// directories. Nothing waits for an effect, and the cards stay in their places.
// The frames are lists: an object with `scale` is the flight of a card, and the tests count those.

import { effectsAllowed } from "../effectsSetting";

/** When a card that has just been played reaches the table, see cardMotion.ts */
export const LANDING_MS = 400;

/** Runs the effect later: the elements are looked for only then, as the table may have been built again. */
export function atMoment(delay: number, effect: () => void): void {
  if (!effectsAllowed()) return;
  setTimeout(() => {
    if (effectsAllowed() && !document.querySelector(".game-over")) effect();
  }, delay);
}

function picture(className: string): HTMLElement {
  const el = document.createElement("div");
  el.className = className;
  el.setAttribute("aria-hidden", "true");
  return el;
}

/** Shows the element in `parent` until its animation ends. */
function play(el: HTMLElement, parent: Element | null, frames: Keyframe[], options: KeyframeAnimationOptions): void {
  if (!parent) return;
  parent.prepend(el);
  el.animate(frames, { fill: "both", ...options }).onfinish = () => el.remove();
}

/** A card hits the table: it jumps, and a ring goes out from it. */
export function strike(card: HTMLElement | null): void {
  if (!card) return;
  card.animate([{ scale: 1 }, { scale: 1.22, offset: 0.3 }, { scale: 0.96, offset: 0.7 }, { scale: 1 }], { duration: 320, easing: "ease-out" });
  ring(card);
}

/** A ring goes out from the middle of the element. */
export function ring(el: HTMLElement | null): void {
  const box = el?.getBoundingClientRect();
  if (!box?.width) return;
  const size = Math.max(box.width, box.height) * 1.1;
  const circle = picture("moment-ring");
  Object.assign(circle.style, { left: `${box.left + box.width / 2 - size / 2}px`, top: `${box.top + box.height / 2 - size / 2}px`, width: `${size}px`, height: `${size}px` });
  play(circle, document.body, [{ transform: "scale(0.5)", opacity: 1 }, { transform: "scale(1.9)", opacity: 0 }], { duration: 520, easing: "ease-out" });
}

/** A number grows for a moment, with a ring. */
export function glow(el: HTMLElement | null): void {
  if (!el) return;
  el.animate([{ transform: "scale(1)" }, { transform: "scale(1.35)", offset: 0.3 }, { transform: "scale(1)" }], { duration: 600, easing: "ease-out" });
  ring(el);
}

export function shakeTable(): void {
  const at = [0, -9, 8, -6, 5, -2, 0];
  document.getElementById("tableCards")?.animate(at.map((x, i) => ({ transform: `translate(${x}px, ${i % 2 ? 4 : 0}px)` })), { duration: 380 });
}

/** The light goes out around the cards, and comes back. */
export function dimTable(): void {
  play(picture("moment-dim"), document.getElementById("gameSection"), [{ opacity: 0 }, { opacity: 1, offset: 0.25 }, { opacity: 1, offset: 0.7 }, { opacity: 0 }], { duration: 1600 });
}

/** The new colour of the table spreads over the old one from the element. */
export function floodTable(from: string, to: string, source: HTMLElement | null, delay: number): void {
  const section = document.getElementById("gameSection");
  const box = section?.getBoundingClientRect();
  if (!effectsAllowed() || !section || !box?.width) return;
  for (const old of section.querySelectorAll(":scope > .moment-flood")) old.remove();
  const place = source?.getBoundingClientRect() ?? box;
  const [x, y] = [place.left + place.width / 2 - box.left, place.top + place.height / 2 - box.top];
  const radius = Math.hypot(Math.max(x, box.width - x), Math.max(y, box.height - y));
  const flood = picture("moment-flood");
  flood.style.background = from;
  const circle = document.createElement("div");
  Object.assign(circle.style, { left: `${x - radius}px`, top: `${y - radius}px`, width: `${2 * radius}px`, height: `${2 * radius}px`, background: to });
  flood.append(circle);
  section.prepend(flood);
  circle.animate([{ transform: "scale(0)" }, { transform: "scale(1)" }], { duration: 650, delay, easing: "ease-in-out", fill: "both" }).onfinish = () => flood.remove();
}

export interface Spot { x: number; y: number }

/** The middle of the element; null if it is not on the screen. */
export function spotOf(el: Element | null | undefined): Spot | null {
  const box = el?.getBoundingClientRect();
  return box && (box.width > 0 || box.height > 0) ? { x: box.left + box.width / 2, y: box.top + box.height / 2 } : null;
}

const CHIP_STEP_MS = 45;

/** Some chips go one after another from one place to the other. */
export function flyChips(from: Spot, to: Spot, count: number): void {
  for (let i = 0; i < count; i++) {
    const chip = picture("moment-chip");
    chip.style.left = `${from.x}px`;
    chip.style.top = `${from.y}px`;
    const [x, y, side] = [to.x - from.x, to.y - from.y, (i % 3) * 9 - 9];
    play(
      chip,
      document.body,
      [
        { transform: "translate(-50%, -50%)", opacity: 1 },
        { transform: `translate(-50%, -50%) translate(${x / 2 + side * 2}px, ${y / 2 + side}px) rotate(200deg)`, opacity: 1, offset: 0.5 },
        { transform: `translate(-50%, -50%) translate(${x + side}px, ${y}px) rotate(400deg)`, opacity: 1, offset: 0.9 },
        { transform: `translate(-50%, -50%) translate(${x + side}px, ${y}px) rotate(400deg)`, opacity: 0 },
      ],
      { duration: 520, delay: i * CHIP_STEP_MS, easing: "ease-in-out" }
    );
  }
}
