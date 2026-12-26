// Drag and Drop module
// Handles drag-and-drop functionality for cards

import type { CardCode } from "../gameTypes";
import { t } from "../i18n/i18n";
import { isConnected } from "./socket";
import { setGame, state } from "./state";
import { playCard } from "./game";
import { canBeat } from "./cards";
import { showWarning } from "./notifications";
import { attackContext, attackProblem, getPlayerTurnFlags } from './gameUi/playerTurn';
import { noteDrop } from './gameUi/cardMotion';

let draggedCard: string | null = null;
let dragImage: HTMLElement | null = null;

let dropZoneInitialized = false;

/**
 * Initialize drag-and-drop functionality
 */
export function initDragAndDrop() {
    // Set up drop zone for the table/board
    setupDropZone();
    // The opponent's move may rebuild the hand while a card is dragged: then there is no "dragend". The
    // pointer sends no events during the dragging, so it is over if there are any.
    document.addEventListener('pointermove', (e) => {
        if (touch) handleTouchMove(e);
        else if (draggedCard) handleDragEnd();
    });
    document.addEventListener('pointerup', handleTouchEnd);
    document.addEventListener('pointercancel', handleTouchEnd);
}


/**
 * Set up the drop zone (can be called multiple times safely)
 */
function setupDropZone() {
    const tableCardsEl = document.getElementById('tableCards');
    if (!tableCardsEl) {
        // If table doesn't exist yet, try again after a short delay
        if (!dropZoneInitialized) {
            setTimeout(setupDropZone, 100);
        }
        return;
    }
    
    // Adding the same listener again has no effect
    tableCardsEl.addEventListener('dragover', handleDragOver);
    tableCardsEl.addEventListener('drop', handleDrop);
    tableCardsEl.addEventListener('dragenter', handleDragEnter);
    tableCardsEl.addEventListener('dragleave', handleDragLeave);
    dropZoneInitialized = true;
    console.log('✅ Drop zone initialized for tableCards');
}

/**
 * Re-initialize drop zone (useful when game state changes)
 */
export function reinitDropZone() {
    // Reset flag to allow re-initialization
    dropZoneInitialized = false;
    // Try to set up again
    setupDropZone();
}

// Track which cards have drag listeners to avoid duplicates
const cardsWithListeners = new WeakMap<HTMLElement, (e: DragEvent) => void>();

/**
 * Make a card element draggable
 * @param {HTMLElement} cardElement - The card DOM element
 * @param {string} card - The card string (e.g., "AS", "10H")
 * @param {boolean} canSelect - Whether the card can be played
 * @param {boolean} isMyAttackTurn - Whether it's the player's attack turn
 * @param {boolean} isMyDefendTurn - Whether it's the player's defend turn
 */
export function makeCardDraggable(
    cardElement: HTMLElement,
    card: CardCode,
    canSelect: boolean,
    isMyAttackTurn: boolean,
    isMyDefendTurn: boolean
) {
    // Remove existing listeners if any
    const oldDragStartHandler = cardsWithListeners.get(cardElement);
    if (oldDragStartHandler) {
        cardElement.removeEventListener('dragstart', oldDragStartHandler);
        cardElement.removeEventListener('dragend', handleDragEnd);
        cardsWithListeners.delete(cardElement);
    }
    
    // Only make draggable if it's the player's turn and the card can be selected
    if ((isMyAttackTurn || isMyDefendTurn) && canSelect && !state.gameState.finished) {
        cardElement.draggable = true;
        cardElement.setAttribute('data-card', card);
        cardElement.classList.add('draggable-card');
        
        // Create handlers
        const dragStartHandler = (e: DragEvent) => handleDragStart(e, card);
        
        // Add listeners
        cardElement.addEventListener('dragstart', dragStartHandler);
        cardElement.addEventListener('dragend', handleDragEnd);
        cardElement.addEventListener('pointerdown', (e) => handleTouchStart(e, card));
        // The hand has been rebuilt while a finger is holding the card
        if (touch?.image && touch.card === card) {
            draggedCardElement = cardElement;
            hideDragSourceCard(cardElement);
        }
        
        // Store handlers for cleanup
        cardsWithListeners.set(cardElement, dragStartHandler);
    } else {
        cardElement.draggable = false;
        cardElement.classList.remove('draggable-card');
    }
}

// Store reference to the dragged card element
let draggedCardElement: HTMLElement | null = null;

const CLASS_DRAG_SOURCE_HIDDEN = 'card-drag-source-hidden';

function hideDragSourceCard(el: HTMLElement) {
    el.classList.add(CLASS_DRAG_SOURCE_HIDDEN);
}

function restoreDragSourceCard(el: HTMLElement) {
    el.classList.remove(CLASS_DRAG_SOURCE_HIDDEN);
}

/**
 * Handle drag start event
 */
function handleDragStart(e: DragEvent, card: CardCode) {
    const cardElement = e.currentTarget as HTMLElement;
    if (touch) {
        e.preventDefault(); // a long press: the finger drags the card without the browser
        return;
    }
    if (!e.dataTransfer) return;
    draggedCard = card;
    draggedCardElement = cardElement;
    
    // Store turn information in dataTransfer
    e.dataTransfer.setData('text/plain', card);
    e.dataTransfer.effectAllowed = 'move';
    
    // Create a custom drag image
    dragImage = cardElement.cloneNode(true) as HTMLElement;
    dragImage.classList.add('drag-custom-image');
    document.body.appendChild(dragImage);
    e.dataTransfer.setDragImage(dragImage, cardElement.offsetWidth / 2, cardElement.offsetHeight / 2);
    
    // Hide the original card immediately when dragging starts
    hideDragSourceCard(cardElement);
    
    // Add dragging class to body for global styles
    document.body.classList.add('card-dragging');
}

/**
 * Handle drag end event
 */
function handleDragEnd() {
    // Only restore card if drop was not successful (card wasn't played)
    // If drop was successful, the card should remain hidden
    if (draggedCardElement && draggedCard) {
        // Check if card is still in hand (if not, it was successfully played)
        if (state.gameState.hand && state.gameState.hand.includes(draggedCard)) {
            // Card is still in hand - restore visibility (drop was cancelled or failed)
            restoreDragSourceCard(draggedCardElement);
        } else {
            // Card was successfully played - keep it hidden
            // The server will update the hand and re-render will remove it
        }
    }
    
    // Remove drag image
    if (dragImage && dragImage.parentNode) {
        dragImage.parentNode.removeChild(dragImage);
    }
    dragImage = null;
    
    // Remove dragging class
    document.body.classList.remove('card-dragging');
    
    // Remove drop zone highlight
    const tableCardsEl = document.getElementById('tableCards');
    if (tableCardsEl) {
        tableCardsEl.classList.remove('drag-over');
    }
    
    draggedCard = null;
    draggedCardElement = null;
}

/**
 * Handle drag over event on drop zone
 */
function handleDragOver(e: DragEvent) {
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
    
    // Add visual feedback
    const tableCardsEl = e.currentTarget as HTMLElement | null;
    if (tableCardsEl) {
        tableCardsEl.classList.add('drag-over');
    }
}

/**
 * Handle drag enter event
 */
function handleDragEnter(e: DragEvent) {
    // Only allow for attack cards, not defending cards
    const isDefender = state.gameState.defenderId === state.playerId;
    const isCurrentPlayer = state.gameState.currentPlayer === state.playerId;
    const isMyDefendTurn = isDefender && isCurrentPlayer;
    
    // Don't show board highlight for defending cards
    if (isMyDefendTurn) {
        e.preventDefault();
        if (e.dataTransfer) e.dataTransfer.dropEffect = 'none';
        return;
    }
    
    e.preventDefault();
    // No visual feedback - removed per user request
}

/**
 * Handle drag leave event
 */
function handleDragLeave() {
    // No visual feedback - removed per user request
}

/** Explain why the card cannot be played here and return it to the hand. */
function rejectDrop(message: string) {
    showWarning(message);
    if (draggedCardElement) {
        restoreDragSourceCard(draggedCardElement);
    }
}

/**
 * Handle drop event
 */
function handleDrop(e: DragEvent) {
    // Check if drop happened on an attack card - if so, let the attack card handler process it
    // Check both target and currentTarget, and also check if we're inside a droppable zone
    const target = e.target as Element;
    const currentTarget = e.currentTarget as Element;
    
    // Check if drop is on or inside a droppable attack card
    const droppableAttackCardEl = target.closest('.droppable-attack-card') || 
                                   target.closest('.droppable-attack-zone')?.querySelector('.droppable-attack-card') ||
                                   (currentTarget !== target && currentTarget.querySelector('.droppable-attack-card'));
    
    // Also check if we're inside a table-card-pair that contains a droppable attack card
    const pairWrapper = target.closest('.table-card-pair');
    const droppableCardInPair = pairWrapper && pairWrapper.querySelector('.droppable-attack-card');
    
    // Get the attack card element (either from direct match or from pair wrapper)
    const attackCardElement = droppableAttackCardEl || droppableCardInPair;
    
    if (attackCardElement) {
        // Extract the attack card string value from the data attribute
        const droppableAttackCard = attackCardElement.getAttribute('data-attack-card');
        
        if (droppableAttackCard && draggedCard) {
            // Drop happened on or inside a droppable attack card
            // The attack card's own drop handler should have processed this,
            // but if it didn't (e.g., handler not attached), we should not show the warning
            // Just return silently - the attack card handler should have handled it
            noteDrop(draggedCard, e.clientX, e.clientY);
            playCard(draggedCard, droppableAttackCard);
            return;
        }
    }
    
    e.preventDefault();
    e.stopPropagation();
    
    // No visual feedback - removed per user request
    
    dropOnTable(e.clientX, e.clientY);
}

/** Attack with the dragged card, or explain why it cannot be played on the table. */
function dropOnTable(x: number, y: number) {
    if (!draggedCard) {
        return;
    }
    
    // Validate that it's the player's turn
    const { isMyAttackTurn, isMyDefendTurn, canThrowIn } = getPlayerTurnFlags(state.gameState, state.playerId);
    
    if (!isMyAttackTurn && !isMyDefendTurn && !canThrowIn) {
        rejectDrop(t("drag.notYourTurn"));
        return;
    }
    
    if (state.gameState.finished) {
        rejectDrop(t("drag.gameFinished"));
        return;
    }
    
    if (!state.gameState.hand.includes(draggedCard)) {
        rejectDrop(t("drag.noCard"));
        return;
    }
    
    // Only allow attack cards to be dropped on the board
    // Defending cards must be dropped directly on attack cards
    // But only show this warning if we're NOT dropping on an attack card (already checked above)
    if (isMyDefendTurn) {
        rejectDrop(t("drag.dropOnAttack"));
        return;
    }
    
    const problem = attackProblem(draggedCard, attackContext(state.gameState));
    if (problem) {
        rejectDrop(t(problem.key, problem.params));
        return;
    }
    
    // Play the card (for attack, no attackCard parameter needed)
    noteDrop(draggedCard, x, y);
    playCard(draggedCard);
}

/**
 * Handle drop event on a specific attack card
 * This allows defending cards to be dropped directly on attacking cards
 */
export function handleDropOnAttackCard(attackCard: CardCode, e: DragEvent) {
    e.preventDefault();
    e.stopPropagation();
    dropOnAttackCard(attackCard, e.clientX, e.clientY);
}

function dropOnAttackCard(attackCard: CardCode, x: number, y: number) {
    if (!draggedCard) {
        return;
    }
    
    // Validate that it's the defender's turn
    const isDefender = state.gameState.defenderId === state.playerId;
    const isCurrentPlayer = state.gameState.currentPlayer === state.playerId;
    const isMyDefendTurn = isDefender && isCurrentPlayer;
    
    if (!isMyDefendTurn) {
        rejectDrop(t("drag.notYourTurnDefend"));
        return;
    }
    
    if (state.gameState.finished) {
        rejectDrop(t("drag.gameFinished"));
        return;
    }
    
    if (!state.gameState.hand.includes(draggedCard)) {
        rejectDrop(t("drag.noCard"));
        return;
    }
    
    // Check if this attack card is already defended
    const tableCards = state.gameState.tableCards || {};
    if (tableCards[attackCard]) {
        rejectDrop(t("drag.alreadyDefended"));
        return;
    }
    
    // Validate that the card can beat this specific attack card
    const canBeatThis = canBeat(attackCard, draggedCard, state.gameState.trumpSuit);
    if (!canBeatThis) {
        rejectDrop(t("drag.cannotBeat"));
        return;
    }
    
    noteDrop(draggedCard, x, y);
    const card = draggedCard;
    void playCard(card, attackCard);
    // Without a connection the card stays in the hand
    if (isConnected()) showDefence(attackCard, card);
}

/** Show the defending card on the table before the server confirms the move. */
export function showDefence(attackCard: CardCode, card: CardCode) {
    const { hand, tableCards } = state.gameState;
    // If the card has left the hand, the server has already answered: its state is newer than ours
    if (!hand.includes(card) || tableCards[attackCard] !== "") {
        return;
    }
    setGame({ tableCards: { ...tableCards, [attackCard]: card }, hand: hand.filter((c) => c !== card) });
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

/** The pair to beat for a card held at this point: the one under it, otherwise the nearest. */
function pairAt(x: number, y: number): HTMLElement | null {
    let nearest: HTMLElement | null = null;
    let least = Infinity;
    for (const pair of document.querySelectorAll<HTMLElement>('#tableCards .droppable-attack-zone')) {
        const { left, right, top, bottom } = pair.getBoundingClientRect();
        const distance = Math.hypot(Math.max(left - x, 0, x - right), Math.max(top - y, 0, y - bottom));
        if (distance < least) {
            least = distance;
            nearest = pair;
        }
    }
    return nearest;
}

function isOverTable(x: number, y: number): boolean {
    const table = document.getElementById('tableCards')?.getBoundingClientRect();
    return !!table && x >= table.left && x <= table.right && y >= table.top && y <= table.bottom;
}

function markPair(pair: HTMLElement | null) {
    document.querySelectorAll('.drag-over-zone').forEach((el) => {
        if (el !== pair) el.classList.remove('drag-over-zone');
    });
    pair?.classList.add('drag-over-zone');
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
    markPair(isOverTable(x, y) ? pairAt(x, y) : null);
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
    if (e.type === 'pointerup' && isOverTable(x, y)) {
        const attackCard = pairAt(x, y)?.querySelector('.droppable-attack-card')?.getAttribute('data-attack-card');
        if (attackCard) dropOnAttackCard(attackCard, x, y);
        else dropOnTable(x, y);
    }
    markPair(null);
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
