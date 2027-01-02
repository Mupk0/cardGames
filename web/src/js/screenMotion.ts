// The way from one screen to another: the poster of a game grows into its page and goes back to its place in the list, and
// the other screens appear softly. The new screen can be used as far as it is seen, so nobody has to wait for the end.
// What is left of the old one is a picture that nothing can find or press.

import { effectsAllowed } from "./effectsSetting";

const OPEN_MS = 380;
const CLOSE_MS = 340;
const APPEAR_MS = 220;
const EASING = "cubic-bezier(0.2, 0.75, 0.25, 1)";

/** What the lobby shows is a place of its own: the list of games, or the page of one. */
export type Place = "list" | "page" | "searching" | "inviting" | "auth" | "otherTab" | "loading" | "table";

interface Box { left: number; top: number; width: number; height: number }

/** The part of `box` that `inner` takes, for `clip-path`. */
export function insetOf(box: Box, inner: Box): string {
  const sides = [
    inner.top - box.top,
    box.left + box.width - inner.left - inner.width,
    box.top + box.height - inner.top - inner.height,
    inner.left - box.left,
  ];
  return `inset(${sides.map((side) => `${Math.max(0, Math.round(side))}px`).join(" ")})`;
}

/** Moves and scales `box` so that the contents at `now` are where they were, at `old`. The origin is its left top corner. */
export function fromOldPlace(box: Box, now: Box, old: Box): string {
  const scale = old.height / now.height;
  const [x, y] = [now.left + now.width / 2 - box.left, now.top + now.height / 2 - box.top];
  const [dx, dy] = [old.left + old.width / 2 - box.left - x * scale, old.top + old.height / 2 - box.top - y * scale];
  return `translate(${dx}px, ${dy}px) scale(${scale})`;
}

let shown: Place | null = null;
/** Ends what is still going on */
let endLast: (() => void) | null = null;

const find = (selector: string) => document.querySelector<HTMLElement>(selector);
const isSeen = (box: Box | undefined): box is Box => !!box && box.width > 0 && box.height > 0;

/** Where the letters are: the element itself may be as wide as the screen. */
function textBox(el: HTMLElement | null): Box | undefined {
  if (!el) return undefined;
  const range = document.createRange();
  range.selectNodeContents(el);
  return range.getBoundingClientRect();
}

function run(animations: Animation[], ghost?: HTMLElement): void {
  const end = () => {
    ghost?.remove();
    animations.forEach((animation) => animation.cancel());
    if (endLast === end) endLast = null;
  };
  endLast = end;
  Promise.all(animations.map(({ finished }) => finished)).then(end, () => {}); // rejected if it has been ended already
}

/** Lays a picture over or under the page, at the place of `box`. */
function layGhost(ghost: HTMLElement, className: string, box: Box): void {
  ghost.classList.add("screen-ghost", className);
  ghost.setAttribute("aria-hidden", "true");
  ghost.inert = true;
  Object.assign(ghost.style, { left: `${box.left}px`, top: `${box.top}px`, width: `${box.width}px`, height: `${box.height}px` });
  document.body.append(ghost);
}

const posterOf = (kind: string) =>
  [...document.querySelectorAll<HTMLElement>("#gameChoiceButtons .poster")].find((poster) => poster.dataset.kind === kind);

function openPoster(kind: string, update: () => void): void {
  const list = find("#gameChoiceButtons");
  const poster = posterOf(kind);
  const from = poster?.getBoundingClientRect();
  const title = textBox(poster?.querySelector<HTMLElement>(".poster-title") ?? null);
  const art = poster?.querySelector(".poster-art")?.getBoundingClientRect();
  const listBox = list?.getBoundingClientRect();
  const ghost = list?.cloneNode(true) as HTMLElement | undefined;
  update();
  const page = find("#lobbySection");
  const to = page?.getBoundingClientRect();
  if (!page || !ghost || !isSeen(from) || !isSeen(listBox) || !isSeen(to)) return;
  for (const el of [ghost, ...ghost.querySelectorAll("[id]")]) el.removeAttribute("id");
  layGhost(ghost, "screen-ghost--under", listBox);

  const timing = { duration: OPEN_MS, easing: EASING };
  const moves = [page.animate([{ clipPath: insetOf(to, from) }, { clipPath: "inset(0px 0px 0px 0px)" }], timing)];
  for (const [el, now, old] of [
    [find("#gameTitle"), textBox(find("#gameTitle")), title],
    [find("#lobbyFan"), find("#lobbyFan")?.getBoundingClientRect(), art],
  ] as const) {
    if (!el || !isSeen(now) || !isSeen(old)) continue;
    moves.push(el.animate([{ transform: fromOldPlace(el.getBoundingClientRect(), now, old), transformOrigin: "0 0" }, { transform: "none", transformOrigin: "0 0" }], timing));
  }
  // Its buttons do not move: they can be pressed already
  const panel = find("#lobbySection .lobby__panel");
  if (panel) moves.push(panel.animate([{ opacity: 0 }, { opacity: 1 }], timing));
  run(moves, ghost);
}

function closePoster(kind: string, update: () => void): void {
  const from = find("#lobbySection")?.getBoundingClientRect();
  update();
  const to = posterOf(kind)?.getBoundingClientRect();
  if (!isSeen(from) || !isSeen(to)) return;
  const ghost = document.createElement("div");
  ghost.dataset.kind = kind; // it has its colour
  layGhost(ghost, "screen-ghost--over", from);
  run([
    ghost.animate([{ clipPath: "inset(0px 0px 0px 0px)", opacity: 1 }, { opacity: 1, offset: 0.55 }, { clipPath: insetOf(from, to), opacity: 0 }], {
      duration: CLOSE_MS, easing: EASING, fill: "forwards",
    }),
  ], ghost);
}

const SECTIONS: Partial<Record<Place, string>> = { auth: "#authSection", otherTab: "#otherTabSection", loading: "#loadingSection" };
/** On the same poster only the picture changes */
const ON_POSTER: readonly Place[] = ["page", "searching", "inviting"];

function appear(before: Place, place: Place): void {
  const samePoster = ON_POSTER.includes(before) && ON_POSTER.includes(place);
  const parts = samePoster
    ? [...document.querySelectorAll<HTMLElement>("#lobbySection > :not(.lobby__panel, .lobby__waiting), .lobby__waiting > *")]
    : [find(SECTIONS[place] ?? "#lobbySection")].filter((el) => el !== null);
  const from = samePoster ? { opacity: 0, transform: "translateY(16px)" } : { opacity: 0 };
  run(parts.filter((el) => isSeen(el.getBoundingClientRect())).map((el) => el.animate([from, {}], { duration: APPEAR_MS, easing: "ease-out" })));
}

/** Call around the change of the page, every time: `kind` is the game whose poster or page is on the screen. */
export function withScreenMotion(place: Place, kind: string, update: () => void): void {
  const before = shown;
  shown = place;
  if (before === place) return update();
  endLast?.();
  // The table has motion of its own, and its cards must not be late
  if (before === null || place === "table" || !effectsAllowed()) return update();
  if (before === "list" && place === "page") return openPoster(kind, update);
  if (before === "page" && place === "list") return closePoster(kind, update);
  update();
  appear(before, place);
}
