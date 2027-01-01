import type { CardCode } from "../../../gameTypes";
import { createCardElement } from "../../cards";

const BOARD = 5;

/** What lies at the place for the bet of a player. */
export interface BetSlice {
  text: string;
  /** Whose it is */
  label: string;
  /** With a picture of a chip */
  chips: boolean;
}

export interface PokerTableSlice {
  /** Changes with every hand, so that its cards are new */
  hand: string;
  board: CardCode[];
  theirs: BetSlice | null;
  mine: BetSlice | null;
  /** Over the cards: the pot, or who has won it */
  title: { label: string; text: string } | null;
  /** Under them, instead of the own bet: the winning combination */
  note: string;
  /** In the empty place for the cards: how the last hand has ended */
  message: string;
}

function element(tag: string, className: string, text = ""): HTMLElement {
  const el = document.createElement(tag);
  el.className = className;
  el.textContent = text;
  return el;
}

function createBet(bet: BetSlice | null, side: string): HTMLElement {
  const el = element("div", `poker-bet poker-bet--${side}`);
  if (!bet) return el;
  const name = element("span", "poker-bet__name", bet.label);
  name.append(element("span", "visually-hidden", ": "));
  const text = element("span", bet.chips ? "poker-bet__text chips" : "poker-bet__text", bet.text);
  el.append(name, text);
  return el;
}

/** The cards that were on the table before: the others are turned up now. */
let shown = { hand: "", cards: 0 };

function createBoard({ hand, board }: PokerTableSlice): HTMLElement {
  const row = element("div", "poker-board");
  const known = shown.hand === hand ? shown.cards : board.length;
  shown = { hand, cards: board.length };
  board.forEach((card, i) => {
    const el = createCardElement(card);
    if (i >= known) {
      el.classList.add("poker-card--new");
      el.style.setProperty("--i", String(i - known));
    }
    row.append(el);
  });
  for (let i = board.length; i < BOARD; i++) {
    const place = element("div", "poker-place");
    place.setAttribute("aria-hidden", "true");
    row.append(place);
  }
  return row;
}

export function patchPokerTable(slice: PokerTableSlice): void {
  document.getElementById("tableCardsContainer")?.classList.remove("hidden");
  const over = element("div", "poker-over");
  const title = element("div", "poker-title");
  title.classList.toggle("poker-title--pot", !!slice.title?.label);
  if (slice.title) {
    const { label, text } = slice.title;
    if (label) title.append(element("span", "poker-title__label", `${label} `));
    title.append(element("strong", "", text));
    title.style.setProperty("--digits", String(text.length)); // a long number is smaller
  }
  over.append(title, createBet(slice.theirs, "theirs"));
  const under = element("div", "poker-under");
  under.append(slice.note ? element("div", "poker-note", slice.note) : createBet(slice.mine, "mine"));
  const table = element("div", "poker-table");
  table.append(over, createBoard(slice), under);
  if (slice.message) table.append(element("div", "poker-message", slice.message));
  // The cards are dealt from the middle: there is no deck to look at
  const deck = element("div", "deck poker-deck");
  deck.setAttribute("aria-hidden", "true");
  document.getElementById("tableCards")?.replaceChildren(deck, table);
}

export interface PokerInfoSlice {
  blinds: string;
  next: string;
  /** How the chips are divided: the share of the player at the bottom, from 0 to 1. A half of the pot is counted for both */
  share: number;
  shareLabel: string;
}

/** The line over the table. */
export function patchPokerInfo({ blinds, next, share, shareLabel }: PokerInfoSlice): void {
  const line = element("div", "poker-info");
  line.append(element("strong", "", blinds));
  if (next) line.append(element("span", "poker-info__dot", " · "), element("span", "poker-info__next", next));
  const bar = element("div", "poker-share");
  bar.setAttribute("role", "img");
  bar.setAttribute("aria-label", shareLabel);
  bar.style.setProperty("--share", String(share));
  document.getElementById("tableNote")?.replaceChildren(line, bar);
}

/** Shows which cards make the winning combination: the others are dimmed. Call after everything is on the page. */
export function markCards(winning: ReadonlySet<CardCode> | null): void {
  for (const card of document.querySelectorAll<HTMLElement>(".poker-board .card, .opponent-hand .card, #hand .card")) {
    const code = card.dataset.card;
    card.classList.toggle("poker-card--best", !!code && !!winning?.has(code));
    card.classList.toggle("poker-card--other", !!code && !!winning && !winning.has(code));
  }
}
