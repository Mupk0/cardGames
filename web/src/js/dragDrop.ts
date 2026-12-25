// Drag and Drop module
// Handles drag-and-drop functionality for cards

import type { CardCode } from "../gameTypes";
import { t } from "../i18n/i18n";
import { state } from "./state";
import { playCard } from "./game";
import { canBeat, parseCard } from "./cards";
import { showWarning } from "./notifications";
import { renderGame } from './render';

let draggedCard: string | null = null;
let dragImage: HTMLElement | null = null;

let dropZoneInitialized = false;

/**
 * Initialize drag-and-drop functionality
 */
export function initDragAndDrop() {
    // Set up drop zone for the table/board
    setupDropZone();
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
            playCard(draggedCard, droppableAttackCard);
            return;
        }
    }
    
    e.preventDefault();
    e.stopPropagation();
    
    // No visual feedback - removed per user request
    
    if (!draggedCard) {
        return;
    }
    
    // Validate that it's the player's turn
    const isAttacker = state.gameState.attackerId === state.playerId;
    const isDefender = state.gameState.defenderId === state.playerId;
    const isCurrentPlayer = state.gameState.currentPlayer === state.playerId;
    const isMyAttackTurn = isAttacker && isCurrentPlayer;
    const isMyDefendTurn = isDefender && isCurrentPlayer;
    
    if (!isMyAttackTurn && !isMyDefendTurn) {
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
    
    // Validate card can be played (only for attack)
    if (isMyAttackTurn) {
        // Check if adding this card would exceed defender's hand size
        // Rule: Attacker cannot play more cards than defender has
        const defender = state.gameState.players?.find(p => p.id === state.gameState.defenderId);
        if (defender) {
            const currentPending = state.gameState.pendingAttacks?.length || 0;
            const currentCommitted = Object.keys(state.gameState.tableCards || {}).length;
            const totalAttackCards = currentCommitted + currentPending + 1; // +1 for this new card
            const defenderHandSize = defender.hand_size !== undefined ? defender.hand_size : (defender.hand?.length || 0);
            
            if (totalAttackCards > defenderHandSize) {
                rejectDrop(t("drag.tooManyAttacks", { n: defenderHandSize }));
                return;
            }
        }
        
        // For attack: check if card value matches existing attacks or if it's the first attack
        const allAttackCards = [
            ...(state.gameState.pendingAttacks || []),
            ...Object.keys(state.gameState.tableCards || {})
        ];
        
        if (allAttackCards.length > 0) {
            const cardValue = parseCard(draggedCard).value;
            const canSelect = allAttackCards.some(attackCard => {
                const attackValue = parseCard(attackCard).value;
                return attackValue === cardValue;
            });
            
            if (!canSelect) {
                rejectDrop(t("drag.sameRankOnly"));
                return;
            }
        }
    }
    
    // Play the card (for attack, no attackCard parameter needed)
    playCard(draggedCard);
}

/**
 * Handle drop event on a specific attack card
 * This allows defending cards to be dropped directly on attacking cards
 */
export function handleDropOnAttackCard(attackCard: CardCode, e: DragEvent) {
    e.preventDefault();
    e.stopPropagation();
    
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
    
    // draggedCard is reset by dragend, long before the animation ends
    const card = draggedCard;
    const source = draggedCardElement;
    const target = e.currentTarget as HTMLElement;
    void playCard(card, attackCard);

    if (!source) {
        showDefence(attackCard, card);
        return;
    }

    // Create animated card that flies from hand to board. The original is hidden only visually, so it
    // still has a position.
    const { offsetWidth: width, offsetHeight: height } = source;
    const from = source.getBoundingClientRect(); // of the tilted card: its middle is the same
    const to = target.getBoundingClientRect();
    const animatedCard = source.cloneNode(true) as HTMLElement;
    animatedCard.classList.add('card-flight-clone');
    animatedCard.classList.remove(CLASS_DRAG_SOURCE_HIDDEN);
    animatedCard.style.setProperty('--flight-left', `${from.left + (from.width - width) / 2}px`);
    animatedCard.style.setProperty('--flight-top', `${from.top + (from.height - height) / 2}px`);
    document.body.appendChild(animatedCard);

    // Force reflow
    void animatedCard.offsetWidth;

    requestAnimationFrame(() => {
        animatedCard.style.setProperty('--flight-left', `${to.left + to.width * 0.31}px`);
        animatedCard.style.setProperty('--flight-top', `${to.top + to.height * 0.21}px`); // as .defend-card-overlay
        animatedCard.style.setProperty('--flight-transform', 'rotate(6deg)');

        setTimeout(() => {
            animatedCard.remove();
            showDefence(attackCard, card);
        }, 300); // Match animation duration
    });
}

/** Show the defending card on the table before the server confirms the move. */
export function showDefence(attackCard: CardCode, card: CardCode) {
    const { hand, tableCards } = state.gameState;
    // If the card has left the hand, the server has already answered: its state is newer than ours
    if (!hand.includes(card) || tableCards[attackCard] !== "") {
        return;
    }
    state.gameState.tableCards = { ...tableCards, [attackCard]: card };
    state.gameState.hand = hand.filter((c) => c !== card);
    renderGame();
}
