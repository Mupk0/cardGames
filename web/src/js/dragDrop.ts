// Dragging cards from the hand to the table, with a mouse and with a finger. Where a card may be played is up to
// the game: an element of the table with `data-drop-target` takes cards, otherwise the table as a whole does.

import type { CardCode } from "../gameTypes";
import { noteDrop } from "./gameUi/cardMotion";
import { showWarning } from "./notifications";
import { state } from "./state";

export interface DropRules {
    /** Why the card cannot be played there, null if it can. `target` is `data-drop-target`, null for the table itself. */
    dropProblem(card: CardCode, target: string | null): string | null;
    /** Plays the card. Called only if there is no problem. */
    drop(card: CardCode, target: string | null): void;
}

let rules: () => DropRules;

let draggedCard: CardCode | null = null;
let draggedCardElement: HTMLElement | null = null;
let dragImage: HTMLElement | null = null;

/** Call once. `currentRules` returns the rules of the game that is being played. */
export function initDragAndDrop(currentRules: () => DropRules) {
    rules = currentRules;
    const table = document.getElementById('tableCards');
    table?.addEventListener('dragenter', (e) => e.preventDefault());
    table?.addEventListener('dragover', handleDragOver);
    table?.addEventListener('dragleave', (e) => {
        if (!table.contains(e.relatedTarget as Node | null)) markTarget(null);
    });
    table?.addEventListener('drop', (e) => {
        e.preventDefault();
        dropAt(e.clientX, e.clientY);
    });
    // The opponent's move may rebuild the hand while a card is dragged: then there is no "dragend". The
    // pointer sends no events during the dragging, so it is over if there are any.
    document.addEventListener('pointermove', (e) => {
        if (touch) handleTouchMove(e);
        else if (draggedCard) handleDragEnd();
    });
    document.addEventListener('pointerup', handleTouchEnd);
    document.addEventListener('pointercancel', handleTouchEnd);
}

/** Lets the player drag a card that has just been put in the hand. */
export function makeCardDraggable(cardElement: HTMLElement, card: CardCode) {
    cardElement.draggable = true;
    cardElement.classList.add('draggable-card');
    cardElement.addEventListener('dragstart', (e) => handleDragStart(e, card));
    cardElement.addEventListener('dragend', handleDragEnd);
    cardElement.addEventListener('pointerdown', (e) => handleTouchStart(e, card));
    // The hand has been rebuilt while a finger is holding the card
    if (touch?.image && touch.card === card) {
        draggedCardElement = cardElement;
        hideDragSourceCard(cardElement);
    }
}

const CLASS_DRAG_SOURCE_HIDDEN = 'card-drag-source-hidden';

function hideDragSourceCard(el: HTMLElement) {
    el.classList.add(CLASS_DRAG_SOURCE_HIDDEN);
}

function restoreDragSourceCard(el: HTMLElement) {
    el.classList.remove(CLASS_DRAG_SOURCE_HIDDEN);
}

function handleDragStart(e: DragEvent, card: CardCode) {
    const cardElement = e.currentTarget as HTMLElement;
    if (touch) {
        e.preventDefault(); // a long press: the finger drags the card without the browser
        return;
    }
    if (!e.dataTransfer) return;
    draggedCard = card;
    draggedCardElement = cardElement;

    e.dataTransfer.setData('text/plain', card);
    e.dataTransfer.effectAllowed = 'move';

    dragImage = cardElement.cloneNode(true) as HTMLElement;
    dragImage.classList.add('drag-custom-image');
    document.body.appendChild(dragImage);
    e.dataTransfer.setDragImage(dragImage, cardElement.offsetWidth / 2, cardElement.offsetHeight / 2);

    hideDragSourceCard(cardElement);
    document.body.classList.add('card-dragging');
}

function handleDragEnd() {
    // A card that has been played stays hidden until the hand is rebuilt without it
    if (draggedCardElement && draggedCard && state.gameState.hand.includes(draggedCard)) {
        restoreDragSourceCard(draggedCardElement);
    }
    dragImage?.remove();
    dragImage = null;
    document.body.classList.remove('card-dragging');
    markTarget(null);
    draggedCard = null;
    draggedCardElement = null;
}

function handleDragOver(e: DragEvent) {
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
    markTarget(targetAt(e.clientX, e.clientY));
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

/** Plays the dragged card, or explains why it cannot be played there and returns it to the hand. */
function dropAt(x: number, y: number) {
    if (!draggedCard) return;
    const target = targetAt(x, y)?.dataset.dropTarget ?? null;
    const problem = rules().dropProblem(draggedCard, target);
    if (problem !== null) {
        showWarning(problem);
        if (draggedCardElement) restoreDragSourceCard(draggedCardElement);
        return;
    }
    noteDrop(draggedCard, x, y);
    rules().drop(draggedCard, target);
}

// ---- Dragging with a finger: browsers have no usual drag-and-drop for it, only one after a long press ----

/** Shorter movements are taps */
const TOUCH_DRAG_PX = 10;
/** The card is held above the finger, to be seen. It is played where its middle is. */
const TOUCH_LIFT_PX = 36;
/** After a longer touch the browser decides whether it was a tap, and sends "click" */
const TAP_MS = 500;
/** How long the browser may take to send "click" after the finger is up */
const LATE_CLICK_MS = 500;

let touch: { id: number; card: CardCode; x: number; y: number; time: number; image: HTMLElement | null } | null = null;

function handleTouchStart(e: PointerEvent, card: CardCode) {
    if (e.pointerType === 'mouse' || touch) return;
    touch = { id: e.pointerId, card, x: e.clientX, y: e.clientY, time: e.timeStamp, image: null };
}

function startTouchDrag(card: CardCode): HTMLElement | null {
    const hand = document.getElementById('hand');
    const cardElement = hand?.querySelector<HTMLElement>(`[data-card="${card}"]`);
    if (!hand || !cardElement) return null;
    try {
        // The card may be removed when the hand is rebuilt; the hand itself stays, and gets all the events
        hand.setPointerCapture(touch!.id);
    } catch {
        // The finger is already up
    }
    const image = cardElement.cloneNode(true) as HTMLElement;
    image.classList.remove('draggable-card', 'hand-card--playable');
    image.classList.add('touch-drag-image');
    image.setAttribute('aria-hidden', 'true');
    document.body.appendChild(image);
    draggedCard = card;
    draggedCardElement = cardElement;
    dragImage = image;
    hideDragSourceCard(cardElement);
    return image;
}

function handleTouchMove(e: PointerEvent) {
    if (!touch || e.pointerId !== touch.id) return;
    if (!touch.image) {
        if (Math.hypot(e.clientX - touch.x, e.clientY - touch.y) < TOUCH_DRAG_PX) return;
        touch.image = startTouchDrag(touch.card);
        if (!touch.image) {
            touch = null;
            return;
        }
    }
    const [x, y] = [e.clientX, e.clientY - TOUCH_LIFT_PX];
    touch.image.style.transform = `translate(${x}px, ${y}px) translate(-50%, -50%)`;
    markTarget(isOverTable(x, y) ? targetAt(x, y) : null);
}

function handleTouchEnd(e: PointerEvent) {
    if (!touch || e.pointerId !== touch.id) return;
    const { image, card, time } = touch;
    touch = null;
    if (!image) {
        if (e.type === 'pointerup' && e.timeStamp - time < TAP_MS) tapCard(card);
        return;
    }
    const [x, y] = [e.clientX, e.clientY - TOUCH_LIFT_PX];
    if (e.type === 'pointerup' && isOverTable(x, y)) dropAt(x, y);
    handleDragEnd();
    ignoreLateClick(); // sent after a short movement, it would play the card
}

/**
 * Chrome sends no "click" for a tap soon after a quick movement: it takes the tap for the end of scrolling.
 * So the card is played when the finger is up.
 */
function tapCard(card: CardCode) {
    const cardElement = document.querySelector<HTMLElement>(`#hand [data-card="${card}"]`);
    if (!cardElement) return;
    cardElement.click();
    ignoreLateClick(); // the hand has changed: it could play the card that is now under the finger
}

/** Ignores the "click" that belongs to the touch that has just ended. */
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
