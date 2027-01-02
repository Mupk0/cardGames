// Moves the cards when the table changes: dealing and drawing from the deck, the beaten cards leaving the
// game, cards being picked up, and the moves of both players. The table and the hand are rebuilt on every change, so the places of the
// cards are remembered before it, and the new elements start from there.

import { createFaceDownCardElement } from "../cards";
import { motionAllowed } from "../dom";
import { effectsAllowed } from "../effectsSetting";
import { playCard, playMove } from "../sound";
import { announceTrump, hideTrumpCall } from "./effects";

const FLIGHT_MS = 450;
const STEP_MS = 80;
const SLIDE_MS = 250;
const EASING = "cubic-bezier(0.3, 0.7, 0.3, 1)";
/** Marks the animations that move cards between places measured on the screen */
const MOVE_ID = "card-move";

interface Place { x: number; y: number; width: number }

export interface CardsOnScreen {
  hand: string[];
  /** Open cards that have been played */
  table: string[];
  /** The player's cards on the table that have not been played yet */
  selected: string[];
  /** Cards that leave the table now go out of the game, and not to a player */
  discarding: boolean;
  /** Cards that leave the table now have been covered by others: they do not go anywhere */
  covered?: boolean;
}

/** The cards on the table as they are drawn. */
export interface TableElements {
  table: HTMLElement[];
  selected: HTMLElement[];
  /** Selected by the opponent, face down */
  hidden: HTMLElement[];
  discarding: boolean;
  covered?: boolean;
}

export interface MotionPlan {
  /** Cards that came to the hand from the deck and from the table */
  drawn: string[];
  returned: string[];
  /** Cards that left the table: out of the game or to another player */
  discarded: string[];
  taken: string[];
  /** Cards that the opponent put on the table */
  played: string[];
  /** Cards that I put on the table, or that moved there when I ended the turn */
  mine: string[];
}

/** What has happened to the cards between two states of the screen. */
export function planMotion(before: CardsOnScreen, after: CardsOnScreen): MotionPlan {
  const fromTable = new Set([...before.table, ...before.selected]);
  const arrived = after.hand.filter((card) => !before.hand.includes(card));
  const still = new Set([...after.hand, ...after.table, ...after.selected]);
  const gone = before.covered ? [] : before.table.filter((card) => !still.has(card));
  return {
    drawn: arrived.filter((card) => !fromTable.has(card)),
    returned: arrived.filter((card) => fromTable.has(card)),
    discarded: before.discarding ? gone : [],
    taken: before.discarding ? [] : gone,
    played: after.table.filter((card) => !fromTable.has(card) && !before.hand.includes(card)),
    mine: [
      ...after.table.filter((card) => before.hand.includes(card) || before.selected.includes(card)),
      ...after.selected.filter((card) => before.hand.includes(card)),
    ],
  };
}

interface Snapshot extends CardsOnScreen {
  elements: Map<string, HTMLElement>;
  places: Map<string, Place>;
  /** Selected by the opponent, face down */
  hidden: { el: HTMLElement; place: Place }[];
}

let shownGameId: string | null = null;
let shownOpponentGameId: string | null = null;
let dealExpected = false;
let opponentDealExpected = false;
/** When the cards picked up by the opponent reach them; null if there are none. */
let takenArriveAt: number | null = null;
let shownDeckSize = 0;
/** Until then the trump card lies face down */
let trumpTurnsAt = 0;
/** When the last of the cards arrives */
let motionEndsAt = 0;
/** Where the player has dropped a card: it goes on from there and not from the hand */
let drop: { card: string; x: number; y: number; at: number } | null = null;

const DROP_VALID_MS = 3000; // the server may reject the move
const LAST_LOOK_MS = 700;

export function noteDrop(card: string, x: number, y: number): void {
  drop = { card, x, y, at: performance.now() };
}

/** Where the card has just been dropped, once; null if it was not dragged. */
function takeDropPlace(card: string, { width }: Place): Place | null {
  if (drop?.card !== card || performance.now() - drop.at >= DROP_VALID_MS) return null;
  const { x, y } = drop;
  drop = null;
  return { x, y, width };
}

/**
 * How long to show the table before the result covers it: until the cards of the last move have arrived,
 * and a moment to look at them. 0 if the game has not ended with a move.
 */
export function lastMoveMs(endedByMove: boolean): number {
  if (!canMove()) return 0;
  const left = Math.max(0, motionEndsAt - performance.now());
  return left > 0 || endedByMove ? left + LAST_LOOK_MS : 0;
}

/** A new game begins: its first cards are dealt. After a reload they just appear. */
export function expectDeal(): void {
  dealExpected = true;
  opponentDealExpected = true;
}

function canMove(): boolean {
  return inSight() && motionAllowed();
}

/** The sounds of the cards do not need motion. */
function inSight(): boolean {
  return (
    !document.hidden &&
    !!document.getElementById("tableCards")?.offsetParent && // the table is in sight
    !document.querySelector(".game-over") // nor covered by the result
  );
}

function placeOf(el: Element): Place {
  const rect = el.getBoundingClientRect();
  // The rectangle of a tilted card is larger than the card, but has the same middle
  return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2, width: (el as HTMLElement).offsetWidth };
}

function deckPlace(): Place | null {
  const deck = document.querySelector<HTMLElement>("#tableCards .deck");
  const card = deck?.querySelector<HTMLElement>(".card") ?? document.querySelector<HTMLElement>("#hand .card");
  if (!deck || !card) return null;
  const rect = deck.getBoundingClientRect();
  return { x: rect.left + card.offsetWidth / 2, y: rect.top + card.offsetHeight / 2, width: card.offsetWidth };
}

/** The end of a hand, where its cards come from and go to. */
function endOfHand(selector: string): Place | null {
  const hand = document.querySelector<HTMLElement>(selector);
  const last = hand?.querySelector<HTMLElement>(".card:last-child");
  if (last) return placeOf(last);
  return hand && { ...placeOf(hand), width: 40 }; // no cards left: about the size of one
}

function cards(selector: string): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>(selector)];
}

function captureCards({ table, selected, hidden, discarding, covered }: TableElements): Snapshot {
  const hand = cards("#hand .card").filter((el) => el.dataset.card); // not the face-down ones
  const code = (el: HTMLElement) => el.dataset.card ?? "";
  const all = [...hand, ...table, ...selected];
  return {
    hand: hand.map(code),
    table: table.map(code),
    selected: selected.map(code),
    discarding,
    covered,
    elements: new Map(all.map((el) => [code(el), el])),
    places: new Map(all.map((el) => [code(el), placeOf(el)])),
    hidden: hidden.map((el) => ({ el, place: placeOf(el) })),
  };
}

interface Flight {
  from: Place;
  startAt: number;
  faceDown: boolean;
  /** How far the card turns on its way, in degrees */
  spin?: number;
}

/** Cards on their way: by the code, or by the number for the face-down cards of the opponent. */
const flights = new Map<string, Flight>();

/** The elements may be rebuilt while the cards are flying: the new ones go on from the same point. */
function resumeFlights(elements: Map<string, HTMLElement>): void {
  for (const [key, el] of elements) {
    const flight = flights.get(key);
    if (flight) fly(key, el, flight);
  }
}

function fly(key: string, el: HTMLElement, flight: Flight): void {
  const delay = flight.startAt - performance.now();
  if (delay <= -FLIGHT_MS) {
    flights.delete(key);
    return;
  }
  flights.set(key, flight);
  arrive(el, flight.from, delay, flight.spin);
  if (flight.faceDown) turn(el, true, delay);
}

/**
 * Puts all the cards in their places at once. Call when the size of the window changes: the flights start from
 * places of the old layout, which may be outside of the new window and would make the page scroll.
 */
export function endCardMotion(): void {
  flights.clear();
  for (const animation of document.getAnimations()) {
    if (animation.id === MOVE_ID) animation.finish();
  }
}

/** Starts the card at another place. `translate` and `scale` leave the tilt in the fan as it is. */
function arrive(el: HTMLElement, from: Place, delay: number, spin = 0): void {
  const to = placeOf(el);
  motionEndsAt = Math.max(motionEndsAt, performance.now() + delay + FLIGHT_MS);
  el.animate(
    {
      translate: [`${from.x - to.x}px ${from.y - to.y}px`, "0 0"],
      scale: [String(from.width / to.width), "1"],
      zIndex: ["5", "5"], // above the cards that lie still
      ...(spin !== 0 && { rotate: [`${spin}deg`, "0deg"] }),
    },
    { id: MOVE_ID, duration: FLIGHT_MS, delay, easing: EASING, fill: "backwards" }
  );
}

/** Cards that stay in the hand make room for the others. */
function slide(el: HTMLElement, from: Place): void {
  const to = placeOf(el);
  const [x, y] = [from.x - to.x, from.y - to.y];
  if (Math.abs(x) < 1 && Math.abs(y) < 1) return;
  el.animate({ translate: [`${x}px ${y}px`, "0 0"] }, { id: MOVE_ID, duration: SLIDE_MS, easing: EASING });
}

/** Shows the back of the card and turns it up, or the other way round. */
function turn(el: HTMLElement, faceUp: boolean, delay: number): void {
  // Not a .card: it must not be counted as one
  const back = document.createElement("div");
  back.className = "card-cover";
  back.append(...createFaceDownCardElement().childNodes);
  el.append(back);
  const animation = back.animate(
    { opacity: faceUp ? [1, 1, 0] : [0, 1, 1] },
    { duration: FLIGHT_MS, delay, fill: "both" }
  );
  if (faceUp) animation.onfinish = () => back.remove();
}

/** The cards that somebody has to take fall apart like a fan: the turn of each of them. */
export function fanSpin(i: number, count: number): number {
  return effectsAllowed() ? (i - (count - 1) / 2) * Math.min(50, 240 / count) : 0;
}

/** Sends a picture of a card that is no longer on the table. */
function leave(el: HTMLElement, tilt: string, from: Place, to: Place, delay: number, faceDown: boolean, spin = 0): void {
  const ghost = el.cloneNode(true) as HTMLElement;
  // Only a picture: nothing may find it as a card
  for (const name of ghost.getAttributeNames()) if (name !== "style") ghost.removeAttribute(name);
  ghost.setAttribute("aria-hidden", "true");
  ghost.className = `${[...el.classList].filter((c) => ["card", "red", "black", "trump"].includes(c) || c.startsWith("look-")).join(" ")} card-ghost`;
  // The size depends on the place
  ghost.style.setProperty("--card-width", `${from.width}px`);
  ghost.style.setProperty("--card-height", `${from.width / 0.7}px`);
  ghost.style.left = `${from.x}px`;
  ghost.style.top = `${from.y}px`;
  const transform = `translate(-50%, -50%) ${tilt === "none" ? "" : tilt}`;
  ghost.style.transform = transform;
  document.body.append(ghost);
  motionEndsAt = Math.max(motionEndsAt, performance.now() + delay + FLIGHT_MS);
  if (faceDown) turn(ghost, false, delay);
  ghost.animate(
    {
      translate: ["0 0", `${to.x - from.x}px ${to.y - from.y}px`],
      scale: ["1", String(to.width / from.width)],
      opacity: [1, 1, 0],
      offset: [0, 0.8, 1],
      ...(spin !== 0 && { transform: [`${transform} rotate(0deg)`, `${transform} rotate(${spin}deg)`] }),
    },
    { id: MOVE_ID, duration: FLIGHT_MS, delay, easing: "ease-in-out", fill: "both" }
  ).onfinish = () => ghost.remove();
}

export interface MotionGame {
  gameId: string | null;
  /** Announced after the deal, if the game has trumps */
  trumpSuit: string | null;
  /** Both hands are face down then, and cards come from both */
  watching: boolean;
  bottomId: string;
  /** Finds the cards on the table. Called before and after the rebuilding. */
  findCards(): TableElements;
  /** Who has played this card of the table. The game may have moved on: it is about the time before the change. */
  playedBy(card: HTMLElement): string | null;
  /** Who selects cards face down, and who takes the cards from the table; also before the change. */
  selectorId: string | null;
  takerId: string | null;
}

/** Call around the rebuilding of the table and the hand. */
export function withCardMotion(game: MotionGame, rebuild: () => void): void {
  const sameGame = game.gameId !== null && game.gameId === shownGameId;
  const before = inSight() && sameGame ? captureCards(game.findCards()) : null;
  // The style is gone together with the element
  const tilts = new Map<string, string>();
  before?.table.forEach((card) => tilts.set(card, getComputedStyle(before.elements.get(card)!).transform));

  const pileBefore = cards("#tableCards .discard .card").length;

  rebuild();
  takenArriveAt = null;

  const after = captureCards(game.findCards());
  if (after.hand.length > 0 || game.watching) shownGameId = game.gameId;
  if (after.table.length + after.selected.length + after.hidden.length > 0) hideTrumpCall();
  if (!inSight() || (after.hand.length === 0 && !before)) return;
  const moving = canMove();

  if (!before) {
    if (dealExpected) after.hand.forEach((_, i) => playCard("slide", i * STEP_MS));
    if (dealExpected && moving) {
      draw(after, after.hand);
      const dealMs = (after.hand.length - 1) * STEP_MS + FLIGHT_MS;
      trumpTurnsAt = performance.now() + dealMs;
      coverTrump();
      if (game.trumpSuit) announceTrump(game.trumpSuit, dealMs + FLIGHT_MS / 2);
    }
    dealExpected = false;
    return;
  }

  const plan = planMotion(before, after);
  playMove(plan, before.selected, STEP_MS, moving ? FLIGHT_MS : 0);
  if (!moving) return;
  coverTrump();
  const stayed = [
    ...after.hand.filter((card) => before.hand.includes(card)),
    ...after.table.filter((card) => before.table.includes(card)),
    ...after.selected.filter((card) => before.selected.includes(card)),
  ];
  resumeFlights(new Map(stayed.map((card) => [card, after.elements.get(card)!])));
  for (const card of after.hand) {
    if (before.hand.includes(card) && !flights.has(card)) slide(after.elements.get(card)!, before.places.get(card)!);
  }
  const now = performance.now();
  for (const card of after.selected) {
    if (!before.selected.includes(card)) continue;
    const place = before.places.get(card)!;
    const from = takeDropPlace(card, place);
    if (from) fly(card, after.elements.get(card)!, { from, startAt: now, faceDown: false });
    else if (!flights.has(card)) slide(after.elements.get(card)!, place);
  }
  plan.returned.forEach((card, i) => {
    const place = before.places.get(card)!;
    const from = takeDropPlace(card, place) ?? place;
    const spin = before.table.includes(card) ? fanSpin(i, plan.returned.length) : 0;
    fly(card, after.elements.get(card)!, { from, startAt: now + i * STEP_MS, faceDown: false, spin });
  });
  plan.mine.forEach((card, i) => {
    const place = before.places.get(card)!;
    const from = takeDropPlace(card, place) ?? place;
    // Selected cards move together to their places on the table
    const delay = before.selected.includes(card) ? 0 : i * STEP_MS;
    fly(card, after.elements.get(card)!, { from, startAt: now + delay, faceDown: false });
  });
  draw(after, plan.drawn);
  const opponent = endOfHand(".opponent-hand");
  const bottom = game.watching ? endOfHand("#hand") : null;
  // The player's own cards are found in the hand one by one, so the others are always about the opponent
  const placeOfPlayer = (id: string | null) => (bottom && id === game.bottomId ? bottom : opponent);
  const takerPlace = placeOfPlayer(game.takerId);
  moveOpponentCards(before, after, plan.played, (card) => placeOfPlayer(game.playedBy(card)), placeOfPlayer(game.selectorId), opponent);

  const pile = document.querySelector<HTMLElement>("#tableCards .discard"); // the table of a finished deal has none
  const pileCard = pile?.querySelector<HTMLElement>(".card:last-child");
  const gone = [...plan.discarded, ...plan.taken];
  gone.forEach((card, i) => {
    const from = before.places.get(card)!;
    const toPlayer = plan.taken.length > 0 && takerPlace;
    const to = toPlayer ? takerPlace : pile && { ...placeOf(pile), width: pileCard?.offsetWidth ?? from.width };
    if (!to) return;
    leave(before.elements.get(card)!, tilts.get(card)!, from, to, i * STEP_MS, !toPlayer, toPlayer ? fanSpin(i, gone.length) : 0);
  });
  // The pile grows when the cards reach it
  if (plan.discarded.length > 0) {
    cards("#tableCards .discard .card")
      .slice(pileBefore)
      .forEach((el, i) => el.animate({ opacity: [0, 1] }, { duration: 100, delay: FLIGHT_MS * 0.8 + i * STEP_MS, fill: "backwards" }));
  }
  if (plan.taken.length > 0 && takerPlace === opponent) takenArriveAt = FLIGHT_MS * 0.8;
}

/** The opponent selects cards face down and then shows them, or plays an open one at once. */
function moveOpponentCards(
  before: Snapshot,
  after: Snapshot,
  played: string[],
  handOf: (card: HTMLElement) => Place | null,
  selector: Place | null,
  opponent: Place | null
): void {
  if (!selector) return;
  const now = performance.now();
  const key = (i: number) => `hidden-${i}`;
  const known = before.hidden.length;
  resumeFlights(new Map(after.hidden.slice(0, known).map(({ el }, i) => [key(i), el])));
  after.hidden.slice(known).forEach(({ el }, i) =>
    fly(key(known + i), el, { from: selector, startAt: now + i * STEP_MS, faceDown: false })
  );
  played.forEach((card, i) =>
    fly(card, after.elements.get(card)!, {
      from: before.hidden[i]?.place ?? handOf(after.elements.get(card)!) ?? selector,
      startAt: now + i * STEP_MS,
      faceDown: true,
    })
  );
  // Selected cards taken back. It is not known which ones: the last ones go
  const takenBack = played.length > 0 ? [] : before.hidden.slice(after.hidden.length);
  takenBack.forEach(({ el, place }, i) => leave(el, "", place, selector, i * STEP_MS, false));
  if (takenBack.length > 0 && selector === opponent) takenArriveAt = FLIGHT_MS * 0.8;
}

/** The trump card is turned up after the deal, also if the table is rebuilt meanwhile. */
function coverTrump(): void {
  const delay = trumpTurnsAt - performance.now();
  const trump = document.querySelector<HTMLElement>("#tableCards .deck-trump");
  if (trump && delay > -FLIGHT_MS) turn(trump, true, delay);
}

function draw(after: Snapshot, drawn: string[]): void {
  const deck = deckPlace();
  if (!deck) return;
  drawn.forEach((card, i) => {
    fly(card, after.elements.get(card)!, { from: deck, startAt: performance.now() + i * STEP_MS, faceDown: true });
  });
}

/** Call around the rebuilding of the opponent's cards, after the table. */
export function withOpponentMotion(game: { gameId: string | null; deckSize: number }, rebuild: () => void): void {
  const count = () => document.querySelectorAll(".opponent-hand .card").length;
  const before = shownOpponentGameId === game.gameId ? count() : 0;
  const isDeal = shownOpponentGameId !== game.gameId;
  const drew = game.deckSize < shownDeckSize;
  rebuild();
  const arrived = cards(".opponent-hand .card").slice(before);
  const deal = isDeal && opponentDealExpected;
  if (count() > 0) {
    shownOpponentGameId = game.gameId;
    opponentDealExpected = false;
  }
  shownDeckSize = game.deckSize;
  if (!inSight()) return;
  if (drew && !isDeal && takenArriveAt === null) arrived.forEach((_, i) => playCard("slide", i * STEP_MS));
  if (!canMove()) return;
  const deck = deckPlace();
  const key = (i: number) => `opponent-${i}`;
  resumeFlights(new Map(cards(".opponent-hand .card").slice(0, before).map((el, i) => [key(i), el])));
  arrived.forEach((el, i) => {
    const delay = i * STEP_MS;
    if (takenArriveAt !== null) {
      el.animate({ opacity: [0, 1] }, { duration: 150, delay: takenArriveAt + delay, fill: "backwards" });
    } else if (deck && (deal || (drew && !isDeal))) {
      fly(key(before + i), el, { from: deck, startAt: performance.now() + delay, faceDown: false });
    }
  });
}
