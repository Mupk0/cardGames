// Lays the hand out as a fan. The numbers go to CSS variables, see `.hand` in game.css.

/** Hands longer than this are straight, and take two rows on a phone. */
const FAN_MAX = 12;

/** `d` is the distance of each card from the middle; `tilt` (degrees) and `drop` (pixels) are per unit of it. */
export function fanShape(count: number): { d: number[]; tilt: number; drop: number } {
  const edge = (count - 1) / 2;
  const d = Array.from({ length: count }, (_, i) => i - edge);
  if (count < 2 || count > FAN_MAX) return { d, tilt: 0, drop: 0 };
  return { d, tilt: Math.min(4, 12 / edge), drop: Math.min(3, 14 / edge ** 2) };
}

export function layOutHand(hand: HTMLElement, cards: HTMLElement[]): void {
  const { d, tilt, drop } = fanShape(cards.length);
  const half = Math.ceil(cards.length / 2);
  const long = cards.length > FAN_MAX;
  hand.classList.toggle("hand--long", long);
  hand.style.setProperty("--gaps", String(Math.max(1, cards.length - 1)));
  hand.style.setProperty("--gaps-half", String(Math.max(1, half - 1)));
  hand.style.setProperty("--tilt", String(tilt));
  hand.style.setProperty("--drop", String(drop));
  cards.forEach((card, i) => {
    card.style.setProperty("--d", String(d[i]));
    if (long && i === half) {
      const lineBreak = document.createElement("div");
      lineBreak.className = "hand-break";
      hand.appendChild(lineBreak);
    }
    hand.appendChild(card);
  });
}
