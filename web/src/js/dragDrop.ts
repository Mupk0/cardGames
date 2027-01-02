// Dragging cards between the hand and the table, with a mouse and with a finger. The browser's own drag-and-drop is
// not used: it does not work with a finger, and shows its own animation when a card is not accepted. Where a card may
// be played is up to the game: an element of the table with `data-drop-target` takes cards, otherwise the table as a
// whole does.

import type { CardCode } from "../gameTypes";
import { motionAllowed } from "./dom";
import { effectsAllowed } from "./effectsSetting";
import { noteDrop } from "./gameUi/cardMotion";
import { showWarning } from "./notifications";
import { state } from "./state";
import { type Swing, swingStep } from "./swing";

export interface DropRules {
    /** Why the card cannot be played there, null if it can. `target` is `data-drop-target`, null for the table itself. */
    dropProblem(card: CardCode, target: string | null): string | null;
    /** Plays the card. Called only if there is no problem. */
    drop(card: CardCode, target: string | null): void;
    /** The card lies there already, and can still be taken back. */
    staysOnTable(card: CardCode, target: string | null): boolean;
    /** Takes a card that lies on the table back into the hand. */
    takeBack(card: CardCode): void;
}

type Origin = "hand" | "table";

interface Drag {
    pointerId: number;
    mouse: boolean;
    card: CardCode;
    from: Origin;
    /** Where and when the button or the finger went down */
    x: number;
    y: number;
    time: number;
    /** The picture under the pointer; null until the pointer has moved far enough */
    image: HTMLElement | null;
    /** Where the middle of the picture is */
    held: [number, number];
    swing: Swing;
}

/** Shorter movements are clicks and taps */
const MOUSE_DRAG_PX = 4;
const TOUCH_DRAG_PX = 10;
/** The card is held above the finger, to be seen. It is played where its middle is. */
const TOUCH_LIFT_PX = 36;
/** After a longer touch the browser decides whether it was a tap, and sends "click" */
const TAP_MS = 500;
/** How long the browser may take to send "click" after the finger is up */
const LATE_CLICK_MS = 500;
const RETURN_MS = 220;

const CLASS_DRAG_SOURCE_HIDDEN = 'card-drag-source-hidden';

let rules: () => DropRules | undefined;

let drag: Drag | null = null;
/** Cards on their way back to their places, hidden there until they arrive */
const returning = new Set<CardCode>();

/** Call once. `currentRules` returns the rules of the game that is being played, if it has any. */
export function initDragAndDrop(currentRules: () => DropRules | undefined) {
    rules = currentRules;
    document.addEventListener('pointermove', handleMove);
    document.addEventListener('pointerup', (e) => handleEnd(e, true));
    document.addEventListener('pointercancel', (e) => handleEnd(e, false));
    document.addEventListener('keydown', (e) => {
        if (e.key === 'Escape' && drag?.image) cancelDrag();
    });
}

/** Lets the player drag a card that has just been put in the hand, or one on the table that can be taken back. */
export function makeCardDraggable(cardElement: HTMLElement, card: CardCode, from: Origin = "hand") {
    if (!rules()) return;
    cardElement.classList.add('draggable-card');
    cardElement.addEventListener('pointerdown', (e) => handleStart(e, card, from));
    // Everything has been rebuilt while the card is held or goes back
    if ((drag?.image && drag.card === card) || returning.has(card)) cardElement.classList.add(CLASS_DRAG_SOURCE_HIDDEN);
}

/** The card in its place. The element is a new one after every change of the game. */
function sourceOf(card: CardCode, from: Origin): HTMLElement | null {
    const place = from === "hand" ? '#hand .card' : '#tableCards .card--selected';
    return document.querySelector<HTMLElement>(`${place}[data-card="${card}"]`);
}

function handleStart(e: PointerEvent, card: CardCode, from: Origin) {
    const mouse = e.pointerType === 'mouse';
    if (mouse && e.button !== 0) return;
    if (drag) {
        if (drag.pointerId !== e.pointerId) return; // another finger
        cancelDrag(); // the browser has not told how the last one ended
    }
    drag = { pointerId: e.pointerId, mouse, card, from, x: e.clientX, y: e.clientY, time: e.timeStamp, image: null, held: [e.clientX, e.clientY], swing: { angle: 0, speed: 0 } };
}

function createDragImage({ card, from, pointerId }: Drag): HTMLElement | null {
    const cardElement = sourceOf(card, from);
    if (!cardElement) return null;
    try {
        // The card may be removed when the hand is rebuilt; its container stays, and gets all the events
        document.getElementById(from === "hand" ? 'hand' : 'tableCards')?.setPointerCapture(pointerId);
    } catch {
        // The finger is already up
    }
    const image = cardElement.cloneNode(true) as HTMLElement;
    image.classList.remove('draggable-card', 'hand-card--playable', 'hand-card--chosen', 'card--selected', 'defend-card-overlay');
    image.classList.add('touch-drag-image');
    image.setAttribute('aria-hidden', 'true');
    image.removeAttribute('tabindex');
    // The size depends on the place
    image.style.setProperty('--card-width', `${cardElement.offsetWidth}px`);
    image.style.setProperty('--card-height', `${cardElement.offsetHeight}px`);
    document.body.appendChild(image);
    cardElement.classList.add(CLASS_DRAG_SOURCE_HIDDEN);
    document.body.classList.add('card-dragging');
    return image;
}

/** The middle of the card that is held. */
function heldAt(e: PointerEvent, { mouse }: Drag): [number, number] {
    return [e.clientX, e.clientY - (mouse ? 0 : TOUCH_LIFT_PX)];
}

function placeImage({ image, held: [x, y], swing }: Drag) {
    if (image) image.style.transform = `translate(${x}px, ${y}px) translate(-50%, -50%) rotate(${swing.angle}deg)`;
}

/** The card swings until it is released. */
function startSwing(held: Drag) {
    let [lastX] = held.held;
    let lastTime = performance.now();
    const step = (now: number) => {
        if (drag !== held) return;
        const ms = now - lastTime;
        if (ms > 0) {
            held.swing = swingStep(held.swing, (held.held[0] - lastX) / ms, ms);
            [lastX] = held.held;
            lastTime = now;
            placeImage(held);
        }
        requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
}

function handleMove(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.pointerId) return;
    if (drag.mouse && !(e.buttons & 1)) {
        cancelDrag(); // the button went up where the page could not see it
        return;
    }
    if (!drag.image) {
        if (Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < (drag.mouse ? MOUSE_DRAG_PX : TOUCH_DRAG_PX)) return;
        drag.image = createDragImage(drag);
        if (!drag.image) {
            drag = null;
            return;
        }
        drag.held = heldAt(e, drag);
        if (effectsAllowed()) startSwing(drag);
    }
    const [x, y] = heldAt(e, drag);
    drag.held = [x, y];
    placeImage(drag);
    markTarget(isOverTable(x, y) ? targetAt(x, y) : null);
}

function handleEnd(e: PointerEvent, released: boolean) {
    if (!drag || e.pointerId !== drag.pointerId) return;
    const ended = drag;
    const [x, y] = heldAt(e, ended);
    if (!ended.image) {
        drag = null;
        if (released && !ended.mouse && e.timeStamp - ended.time < TAP_MS) tapCard(ended.card, ended.from);
        return;
    }
    if (!released) {
        cancelDrag();
        return;
    }
    endDrag();
    if (dropAt(ended, x, y)) {
        ended.image.remove();
        sourceOf(ended.card, "hand")?.classList.remove(CLASS_DRAG_SOURCE_HIDDEN);
    } else {
        returnToPlace(ended.image, ended.card, ended.from);
    }
    ignoreLateClick(); // sent after a short movement, it would play the card
}

function endDrag() {
    drag = null;
    document.body.classList.remove('card-dragging');
    markTarget(null);
}

function cancelDrag() {
    const cancelled = drag;
    endDrag();
    if (cancelled?.image) returnToPlace(cancelled.image, cancelled.card, cancelled.from);
}

/** Moves the card, or explains why it cannot be put there. False if it stays where it was. */
function dropAt({ card, from }: Drag, x: number, y: number): boolean {
    const game = rules();
    if (!game) return false;
    const overTable = isOverTable(x, y);
    if (from === "table") {
        if (!sourceOf(card, from)) return true; // the round has ended meanwhile
        if (!overTable) {
            noteDrop(card, x, y);
            game.takeBack(card);
            return !sourceOf(card, from);
        }
    } else if (!overTable) {
        return false;
    }
    const target = targetAt(x, y)?.dataset.dropTarget ?? null;
    if (game.staysOnTable(card, target)) return false;
    const problem = game.dropProblem(card, target);
    if (problem !== null) {
        showWarning(problem);
        return false;
    }
    noteDrop(card, x, y);
    game.drop(card, target);
    return game.staysOnTable(card, target) || !state.gameState.hand.includes(card);
}

/** The card goes from the pointer straight to its place, and only then appears there. */
function returnToPlace(image: HTMLElement, card: CardCode, from: Origin) {
    const finish = () => {
        image.remove();
        returning.delete(card);
        if (drag?.image && drag.card === card) return;
        for (const origin of ["hand", "table"] as const) sourceOf(card, origin)?.classList.remove(CLASS_DRAG_SOURCE_HIDDEN);
    };
    const place = sourceOf(card, from);
    if (!place || !motionAllowed()) {
        finish();
        return;
    }
    returning.add(card);
    // The rectangle of a tilted card is larger than the card, but has the same middle
    const { left, top, width, height } = place.getBoundingClientRect();
    const { transform, boxShadow } = getComputedStyle(place);
    const { a, b } = new DOMMatrix(transform);
    const end = `translate(${left + width / 2}px, ${top + height / 2}px) translate(-50%, -50%) rotate(${Math.atan2(b, a)}rad)`;
    const animation = image.animate(
        { transform: [image.style.transform, end], boxShadow: [getComputedStyle(image).boxShadow, boxShadow] },
        { duration: RETURN_MS, easing: 'ease-out', fill: 'forwards' }
    );
    animation.onfinish = finish;
    animation.oncancel = finish;
}

/** What takes a card dropped at this point: the target under it, otherwise the nearest; null if there are none. */
function targetAt(x: number, y: number): HTMLElement | null {
    let nearest: HTMLElement | null = null;
    let least = Infinity;
    for (const target of document.querySelectorAll<HTMLElement>('#tableCards [data-drop-target]')) {
        const { left, right, top, bottom } = target.getBoundingClientRect();
        const distance = Math.hypot(Math.max(left - x, 0, x - right), Math.max(top - y, 0, y - bottom));
        if (distance < least) {
            least = distance;
            nearest = target;
        }
    }
    return nearest;
}

/** On a phone on its side the table goes a little under the hand: a card held there is still in the hand. */
function isOverTable(x: number, y: number): boolean {
    const table = document.getElementById('tableCards')?.getBoundingClientRect();
    const handTop = document.getElementById('hand')?.getBoundingClientRect().top ?? Infinity;
    return !!table && x >= table.left && x <= table.right && y >= table.top && y <= table.bottom && y < handTop;
}

function markTarget(target: HTMLElement | null) {
    document.querySelectorAll('.drag-over-zone').forEach((el) => {
        if (el !== target) el.classList.remove('drag-over-zone');
    });
    target?.classList.add('drag-over-zone');
}

/**
 * Chrome sends no "click" for a tap soon after a quick movement: it takes the tap for the end of scrolling.
 * So the card is played or taken back when the finger is up.
 */
function tapCard(card: CardCode, from: Origin) {
    const cardElement = sourceOf(card, from);
    if (!cardElement) return;
    cardElement.click();
    ignoreLateClick(); // the hand has changed: it could play the card that is now under the finger
}

/** Ignores the "click" that belongs to the touch or the dragging that has just ended. */
function ignoreLateClick() {
    const ignoreClick = (click: Event) => {
        click.preventDefault();
        click.stopPropagation();
        stopIgnoring();
    };
    const stopIgnoring = () => {
        clearTimeout(timer);
        document.removeEventListener('click', ignoreClick, { capture: true });
        document.removeEventListener('pointerdown', stopIgnoring, { capture: true });
    };
    const timer = setTimeout(stopIgnoring, LATE_CLICK_MS);
    document.addEventListener('click', ignoreClick, { capture: true });
    // The next touch is a new tap
    document.addEventListener('pointerdown', stopIgnoring, { capture: true });
}
