// Who plays against whom: two stripes meet in the middle of the table while the cards are being dealt. The hand and the
// buttons stay free, and the first touch or key takes the stripes away.

import { effectsAllowed } from "../effectsSetting";
import { currentModule } from "../games";
import { bottomPlayerId, state } from "../state";

/** The trump suit is announced at the same place after the deal, see cardMotion.ts */
const INTRO_MS = 1050;

let expected = false;
let endIntro: (() => void) | null = null;

/** A new game begins. After a reload there is no introduction. */
export function expectIntro(): void {
  expected = true;
}

function stripe(side: "mine" | "theirs", name: string, rating: number | undefined): HTMLElement {
  const el = document.createElement("div");
  el.className = `intro__player intro__player--${side}`;
  const title = document.createElement("span");
  title.className = "poster-title intro__name";
  title.textContent = name;
  el.append(title);
  if (rating !== undefined) {
    const points = document.createElement("span");
    points.className = "intro__rating";
    points.textContent = String(rating);
    el.append(points);
  }
  return el;
}

/** Call after the game has been shown. */
export function introducePlayers(): void {
  const { players } = state.gameState;
  if (!expected || players.length < 2) return;
  expected = false;
  endIntro?.();
  if (!effectsAllowed()) return;
  const me = players.find((p) => p.id === bottomPlayerId(state));
  const opponent = players.find((p) => p !== me);
  if (!me || !opponent) return;
  const box = document.createElement("div");
  box.className = "intro";
  box.dataset.kind = currentModule().kind; // the colours of its poster, not of the table
  box.setAttribute("aria-hidden", "true"); // the names are on the plates of the players
  const theirs = stripe("theirs", opponent.username || opponent.id, opponent.rating);
  const mine = stripe("mine", me.username || me.id, me.rating);
  box.append(theirs, mine);
  document.getElementById("tableCardsContainer")?.append(box);

  const listening = new AbortController();
  const end = () => {
    listening.abort();
    box.remove();
    endIntro = null;
  };
  endIntro = end;
  for (const type of ["pointerdown", "keydown"]) document.addEventListener(type, end, { signal: listening.signal, capture: true });
  const pass = (from: string, to: string) => [
    { transform: `translateX(${from})`, easing: "cubic-bezier(0.1, 0.8, 0.3, 1)" },
    { transform: "none", offset: 0.28 },
    { transform: "none", offset: 0.8, easing: "ease-in" },
    { transform: `translateX(${to})` },
  ];
  theirs.animate(pass("-101%", "101%"), { duration: INTRO_MS, fill: "both" });
  mine.animate(pass("101%", "-101%"), { duration: INTRO_MS, fill: "both" }).onfinish = end;
}
