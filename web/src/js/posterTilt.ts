// The posters of the games lean a little towards the mouse.

import { effectsAllowed } from "./effectsSetting";

const MOST_DEG = 4;

/** How far a poster leans when the mouse is at this part of it, from 0 to 1 on both axes. */
export function tiltAt(x: number, y: number): { x: number; y: number } {
  const lean = (part: number) => (Math.min(1, Math.max(0, part)) - 0.5) * 2 * MOST_DEG;
  return { x: 0 - lean(y), y: lean(x) };
}

export function initPosterTilt(): void {
  const list = document.getElementById("gameChoiceButtons");
  let tilted: HTMLElement | null = null;
  const straighten = () => {
    tilted?.classList.remove("poster--tilted");
    tilted = null;
  };
  list?.addEventListener("pointermove", (e) => {
    const poster = e.pointerType === "mouse" && effectsAllowed() ? (e.target as Element).closest<HTMLElement>(".poster") : null;
    if (poster !== tilted) straighten();
    if (!poster) return;
    tilted = poster;
    // Without the lean, or the poster would follow its own movement
    const tilt = tiltAt((e.clientX + scrollX - poster.offsetLeft) / poster.offsetWidth, (e.clientY + scrollY - poster.offsetTop) / poster.offsetHeight);
    poster.style.setProperty("--tilt-x", `${tilt.x}deg`);
    poster.style.setProperty("--tilt-y", `${tilt.y}deg`);
    poster.classList.add("poster--tilted");
  });
  list?.addEventListener("pointerleave", straighten);
  list?.addEventListener("click", straighten, { capture: true }); // it grows into its page from its usual place
}
