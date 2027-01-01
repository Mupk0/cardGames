// Pictures of the jack, the queen, the king and the ace. They are drawn in the color of the suit
// (currentColor), the paper and the gold of the card, which come from game.css.

const LINE = 'stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"';
const GOLD = 'class="card-art__gold"';
const PAPER = 'class="card-art__paper"';
const INK = 'fill="currentColor"';

const SHOULDERS = `<path d="M2 96C2 76 16 69 35 69C54 69 68 76 68 96Z" ${INK}/>`;
const NECK = `<path d="M29 54H41V68L35 76L29 68Z" ${PAPER} ${LINE}/>`;
const FACE =
  `<path d="M23 34C23 24 47 24 47 34V44C47 54 41 60 35 60C29 60 23 54 23 44Z" ${PAPER} ${LINE}/>` +
  `<circle cx="30" cy="40" r="1.7" ${INK}/><circle cx="40" cy="40" r="1.7" ${INK}/>`;
const SMILE = `<path d="M31.5 52.5Q35 55 38.5 52.5" fill="none" ${LINE}/>`;

/** From the waist up, in a box of 70 x 96. */
const FIGURES: Record<string, string> = {
  // A beret with a feather
  J:
    `<path d="M20 32C16 44 17 54 21 60H49C53 54 54 44 50 32Z" ${INK}/>${SHOULDERS}${NECK}` +
    `<path d="M20 71L35 80L50 71L47 66L35 73L23 66Z" ${GOLD}/>${FACE}${SMILE}` +
    `<path d="M17 32C12 18 26 11 40 14C54 16 56 25 53 32C44 27 26 27 17 32Z" ${INK}/>` +
    `<path d="M17 32C26 27 44 27 53 32" class="card-art__band"/>` +
    `<path d="M46 24C50 10 60 4 68 5C68 14 60 23 48 27Z" ${GOLD} ${LINE}/>`,
  // Long hair and a small crown
  Q:
    `<path d="M19 34C12 50 14 66 10 74C20 80 50 80 60 74C56 66 58 50 51 34Z" ${INK}/>${SHOULDERS}${NECK}` +
    `<path d="M17 74L35 92L53 74L46 70L35 81L24 70Z" ${GOLD}/>${FACE}${SMILE}` +
    `<path d="M22 31C24 22 46 22 48 31C44 28 26 28 22 31Z" ${INK}/>` +
    `<path d="M21 27L19 14L28 20L35 9L42 20L51 14L49 27C42 23 28 23 21 27Z" ${GOLD} ${LINE}/>` +
    `<circle cx="35" cy="8" r="3" ${GOLD} ${LINE}/>`,
  // A beard and a large crown
  K:
    `${SHOULDERS}${NECK}` +
    `<path d="M4 88C10 74 22 69 29 67L35 78L41 67C48 69 60 74 66 88L58 96H48L35 82L22 96H12Z" ${GOLD}/>${FACE}` +
    `<path d="M22 42C24 48 28 48 35 47C42 48 46 48 48 42C50 58 43 70 35 72C27 70 20 58 22 42Z" ${INK}/>` +
    `<path d="M31 53H39" class="card-art__mouth"/>` +
    `<path d="M19 32L15 10L26 19L35 5L44 19L55 10L51 32Z" ${GOLD} ${LINE}/><path d="M20 27H50" ${LINE}/>`,
};

/** In a box of 24 x 24. */
const SUITS: Record<string, string> = {
  S: "M12 2C9 7 3 10 3 15a4.5 4.5 0 0 0 8 3c0 2-1 3-2.5 4h7c-1.5-1-2.5-2-2.5-4a4.5 4.5 0 0 0 8-3c0-5-6-8-9-13z",
  H: "M12 21.5C5 15.5 2 12 2 8a5 5 0 0 1 10-1.5A5 5 0 0 1 22 8c0 4-3 7.5-10 13.5z",
  D: "M12 1.5l8 10.5-8 10.5-8-10.5z",
  C: "M12 2a4.6 4.6 0 0 0-3.8 7.2A4.6 4.6 0 1 0 11 16.2c0 2.8-1 4.3-2.5 5.8h7c-1.5-1.5-2.5-3-2.5-5.8a4.6 4.6 0 1 0 2.8-7A4.6 4.6 0 0 0 12 2z",
};

/** The suit in a golden circle with rays, around the point 0, 0. */
function ace(suit: string, middle = true): string {
  const pip = (size: number, paint: string) =>
    `<path transform="scale(${size / 24}) translate(-12 -12)" d="${SUITS[suit]}" ${paint}/>`;
  const rays = Array.from(
    { length: 24 },
    (_, i) => `<path transform="rotate(${i * 15})" d="M29 0H${i % 2 ? 32.5 : 36}" class="card-art__ray"/>`
  );
  return `<circle r="26" class="card-art__ray"/>${rays.join("")}${pip(36, INK)}${middle ? pip(11, GOLD) : ""}`;
}

/** SVG markup of the suit. The characters ♠♥♦♣ look different on every device, and are tiny in Safari. */
export function suitIcon(suit: string): string {
  return suit in SUITS ? `<svg class="suit-icon" viewBox="0 0 24 24"><path d="${SUITS[suit]}" ${INK}/></svg>` : "";
}

/** SVG markup of a figure without its card, for a poster. The lower edge is cut off: it stands on something. */
export const figure = (value: "J" | "Q" | "K") =>
  `<svg viewBox="0 2 70 84" preserveAspectRatio="xMidYMax meet">${FIGURES[value]}</svg>`;

/** SVG markup of the large sign of an ace, for a poster. */
export const aceSign = (suit: string) => `<svg viewBox="-38 -38 76 76">${ace(suit, false)}</svg>`;

/** SVG markup of a closed letter with a heart on its seal. */
export const envelope = () =>
  `<svg viewBox="-60 -46 120 92"><g transform="rotate(-5)"><path d="M-50 -33H50V33H-50Z" ${PAPER}/>` +
  `<path d="M-50 -33L0 6L50 -33" fill="none" ${LINE}/><circle cy="4" r="11" class="card-art__seal"/>` +
  `<path transform="translate(0 4.5) scale(0.5) translate(-12 -12)" d="${SUITS.H}" ${PAPER}/></g></svg>`;

/** SVG markup of the picture, or "" for the cards from 2 to 10. */
export function cardArt(value: string, suit: string): string {
  if (!(suit in SUITS)) return "";
  const picture =
    value === "A"
      ? `<g transform="translate(59 98)">${ace(suit)}</g>`
      : value in FIGURES && `<g transform="translate(25 47)">${FIGURES[value]}</g>`;
  return picture ? `<svg viewBox="0 0 100 143" preserveAspectRatio="xMidYMax meet">${picture}</svg>` : "";
}
