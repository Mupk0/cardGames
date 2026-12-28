// The cards of Uno. The drawings are our own.

import type { CardCode } from "../../../gameTypes";
import { t } from "../../../i18n/i18n";
import { COLORS, parseUnoCard } from "./rules";

/** A sign for every color, for those who mix the colors up. In a box of 24 x 24. */
const SIGNS: Record<string, string> = {
  R: '<circle cx="12" cy="12" r="9"/>',
  Y: '<path d="M12 2l3 6.6 7 .8-5.2 4.8 1.4 7L12 17.7 5.8 21.2l1.4-7L2 9.4l7-.8z"/>',
  G: '<path d="M12 3l10 18H2z"/>',
  B: '<rect x="3.5" y="3.5" width="17" height="17" rx="2"/>',
};
const LINE = 'fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"';
/** The values that are pictures. */
const PICTURES: Record<string, string> = {
  S: `<g ${LINE}><circle cx="12" cy="12" r="9"/><path d="M6 18L18 6"/></g>`,
  R: `<g ${LINE}><path d="M7 20V5M3 9l4-4 4 4M17 4v15M13 15l4 4 4-4"/></g>`,
  W: COLORS.map((color, i) => `<rect class="look-fill-${color}" x="${i % 2 ? 12.5 : 2}" y="${i < 2 ? 2 : 12.5}" width="9.5" height="9.5" rx="2"/>`).join(""),
};
const TEXTS: Record<string, string> = { D: "+2", F: "+4" };

const svg = (content: string) => `<svg class="suit-icon" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">${content}</svg>`;

/** Only our own drawings get into innerHTML: a value or a color that is not known has none. */
function drawn(className: string, content: string | undefined, text = ""): HTMLElement {
  const el = document.createElement("div");
  el.className = className;
  if (content) el.innerHTML = svg(content);
  else el.textContent = text;
  return el;
}

/** The sign of a color, as large as the font size of the element. */
export const createColorSign = (color: string, className = "uno-sign") => drawn(className, SIGNS[color]);

export const colorName = (color: string) => (color in SIGNS ? t(`uno.color.${color}`) : "");

/** In words, e.g. "red 7". */
export function unoCardLabel(card: CardCode): string {
  const { color, value } = parseUnoCard(card);
  const name = /\d/.test(value) ? value : t(`uno.value.${value}`);
  return color ? t("uno.card", { color: colorName(color), value: name }) : name;
}

export function createUnoCard(card: CardCode): HTMLElement {
  const { color, value } = parseUnoCard(card);
  const el = document.createElement("div");
  el.className = `card look-uno look-uno-${color || "black"}`;
  el.dataset.card = card;
  el.setAttribute("role", "img");
  el.setAttribute("aria-label", unoCardLabel(card));
  const index = drawn("card-index", undefined);
  index.append(drawn("card-value", PICTURES[value], TEXTS[value] ?? value));
  if (color) index.append(createColorSign(color, "card-suit"));
  el.append(index, drawn("card-suit-large", PICTURES[value], TEXTS[value] ?? value));
  if (value === "F") el.append(drawn("look-colors", PICTURES.W));
  return el;
}
