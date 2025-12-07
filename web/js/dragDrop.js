// Drag and Drop module
// Handles drag-and-drop functionality for cards

import { state } from './state.js';
import { playCard } from './game.js';
import { canBeatAnyAttackCard, parseCard } from './cards.js';
import { showWarning } from './notifications.js';

let draggedCard = null;
let dragImage = null;

let dropZoneInitialized = false;

/**
 * Initialize drag-and-drop functionality
 */
export function initDragAndDrop() {
    // Set up drop zone for the table/board
    setupDropZone();
}

// Store drop zone handlers to avoid duplicates
let dropZoneHandlers = null;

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
    
    // Remove existing listeners if re-initializing
    if (dropZoneInitialized && dropZoneHandlers) {
        tableCardsEl.removeEventListener('dragover', dropZoneHandlers.dragOver);
        tableCardsEl.removeEventListener('drop', dropZoneHandlers.drop);
        tableCardsEl.removeEventListener('dragenter', dropZoneHandlers.dragEnter);
        tableCardsEl.removeEventListener('dragleave', dropZoneHandlers.dragLeave);
    }
    
    // Add or re-add listeners
    dropZoneHandlers = {
        dragOver: handleDragOver,
        drop: handleDrop,
        dragEnter: handleDragEnter,
        dragLeave: handleDragLeave
    };
    
    tableCardsEl.addEventListener('dragover', dropZoneHandlers.dragOver);
    tableCardsEl.addEventListener('drop', dropZoneHandlers.drop);
    tableCardsEl.addEventListener('dragenter', dropZoneHandlers.dragEnter);
    tableCardsEl.addEventListener('dragleave', dropZoneHandlers.dragLeave);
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
const cardsWithListeners = new WeakMap();

/**
 * Make a card element draggable
 * @param {HTMLElement} cardElement - The card DOM element
 * @param {string} card - The card string (e.g., "AS", "10H")
 * @param {boolean} canSelect - Whether the card can be played
 * @param {boolean} isMyAttackTurn - Whether it's the player's attack turn
 * @param {boolean} isMyDefendTurn - Whether it's the player's defend turn
 */
export function makeCardDraggable(cardElement, card, canSelect, isMyAttackTurn, isMyDefendTurn) {
    // Remove existing listeners if any
    if (cardsWithListeners.has(cardElement)) {
        const { dragStartHandler, dragEndHandler } = cardsWithListeners.get(cardElement);
        cardElement.removeEventListener('dragstart', dragStartHandler);
        cardElement.removeEventListener('dragend', dragEndHandler);
        cardsWithListeners.delete(cardElement);
    }
    
    // Only make draggable if it's the player's turn and the card can be selected
    if ((isMyAttackTurn || isMyDefendTurn) && canSelect && !state.gameState.finished) {
        cardElement.draggable = true;
        cardElement.setAttribute('data-card', card);
        cardElement.classList.add('draggable-card');
        
        // Create handlers
        const dragStartHandler = (e) => handleDragStart(e, card, isMyAttackTurn, isMyDefendTurn);
        const dragEndHandler = handleDragEnd;
        
        // Add listeners
        cardElement.addEventListener('dragstart', dragStartHandler);
        cardElement.addEventListener('dragend', dragEndHandler);
        
        // Store handlers for cleanup
        cardsWithListeners.set(cardElement, { dragStartHandler, dragEndHandler });
    } else {
        cardElement.draggable = false;
        cardElement.classList.remove('draggable-card');
    }
}

// Store reference to the dragged card element
let draggedCardElement = null;

/**
 * Handle drag start event
 */
function handleDragStart(e, card, isMyAttackTurn, isMyDefendTurn) {
    draggedCard = card;
    draggedCardElement = e.target;
    
    // Store turn information in dataTransfer
    e.dataTransfer.setData('text/plain', card);
    e.dataTransfer.effectAllowed = 'move';
    
    // Create a custom drag image
    const cardElement = e.target;
    dragImage = cardElement.cloneNode(true);
    dragImage.style.position = 'absolute';
    dragImage.style.top = '-1000px';
    dragImage.style.opacity = '0.8';
    dragImage.style.transform = 'rotate(5deg)';
    dragImage.style.pointerEvents = 'none';
    document.body.appendChild(dragImage);
    e.dataTransfer.setDragImage(dragImage, cardElement.offsetWidth / 2, cardElement.offsetHeight / 2);
    
    // Hide the original card immediately when dragging starts
    cardElement.style.opacity = '0';
    cardElement.style.visibility = 'hidden';
    
    // Add dragging class to body for global styles
    document.body.classList.add('card-dragging');
}

/**
 * Handle drag end event
 */
function handleDragEnd(e) {
    // Only restore card if drop was not successful (card wasn't played)
    // If drop was successful, the card should remain hidden
    if (draggedCardElement && draggedCard) {
        // Check if card is still in hand (if not, it was successfully played)
        if (state.gameState.hand && state.gameState.hand.includes(draggedCard)) {
            // Card is still in hand - restore visibility (drop was cancelled or failed)
            draggedCardElement.style.opacity = '';
            draggedCardElement.style.visibility = '';
            draggedCardElement.style.transform = '';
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
function handleDragOver(e) {
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    
    // Add visual feedback
    const tableCardsEl = e.currentTarget;
    if (tableCardsEl) {
        tableCardsEl.classList.add('drag-over');
    }
}

/**
 * Handle drag enter event
 */
function handleDragEnter(e) {
    e.preventDefault();
    const tableCardsEl = e.currentTarget;
    if (tableCardsEl) {
        tableCardsEl.classList.add('drag-over');
    }
}

/**
 * Handle drag leave event
 */
function handleDragLeave(e) {
    // Only remove highlight if we're actually leaving the drop zone
    // (not just moving between child elements)
    const tableCardsEl = e.currentTarget;
    if (tableCardsEl && !tableCardsEl.contains(e.relatedTarget)) {
        tableCardsEl.classList.remove('drag-over');
    }
}

/**
 * Handle drop event
 */
function handleDrop(e) {
    e.preventDefault();
    e.stopPropagation();
    
    const tableCardsEl = e.currentTarget;
    if (tableCardsEl) {
        tableCardsEl.classList.remove('drag-over');
    }
    
    if (!draggedCard) {
        return;
    }
    
    // Validate that it's the player's turn
    const isAttacker = state.gameState.attackerId === state.playerId;
    const isDefender = state.gameState.defenderId === state.playerId;
    const isCurrentPlayer = state.gameState.currentPlayer === state.playerId;
    const isMyAttackTurn = state.gameState.phase === "attack" && isAttacker && isCurrentPlayer;
    const isMyDefendTurn = state.gameState.phase === "defend" && isDefender && isCurrentPlayer;
    
    if (!isMyAttackTurn && !isMyDefendTurn) {
        showWarning("Not your turn");
        // Restore card visibility if validation fails
        if (draggedCardElement) {
            draggedCardElement.style.opacity = '';
            draggedCardElement.style.visibility = '';
        }
        return;
    }
    
    if (state.gameState.finished) {
        showWarning("Game is finished");
        // Restore card visibility if validation fails
        if (draggedCardElement) {
            draggedCardElement.style.opacity = '';
            draggedCardElement.style.visibility = '';
        }
        return;
    }
    
    if (!state.gameState.hand.includes(draggedCard)) {
        showWarning("You don't have this card");
        // Restore card visibility if validation fails
        if (draggedCardElement) {
            draggedCardElement.style.opacity = '';
            draggedCardElement.style.visibility = '';
        }
        return;
    }
    
    // Validate card can be played
    if (isMyAttackTurn) {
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
                showWarning("You can only select cards with the same value (rank) as existing attack cards");
                // Restore card visibility if validation fails
                if (draggedCardElement) {
                    draggedCardElement.style.opacity = '';
                    draggedCardElement.style.visibility = '';
                }
                return;
            }
        }
    } else if (isMyDefendTurn) {
        // For defense: check if card can beat any undefended attack card
        const undefendedAttackCards = Object.entries(state.gameState.tableCards || {})
            .filter(([_, defendCard]) => !defendCard)
            .map(([attackCard]) => attackCard);
        
        if (undefendedAttackCards.length === 0) {
            showWarning("No attack cards to defend");
            // Restore card visibility if validation fails
            if (draggedCardElement) {
                draggedCardElement.style.opacity = '';
                draggedCardElement.style.visibility = '';
            }
            return;
        }
        
        const canBeatAny = canBeatAnyAttackCard(draggedCard, undefendedAttackCards, state.gameState.trumpSuit);
        if (!canBeatAny) {
            showWarning("This card cannot beat any of the attack cards");
            // Restore card visibility if validation fails
            if (draggedCardElement) {
                draggedCardElement.style.opacity = '';
                draggedCardElement.style.visibility = '';
            }
            return;
        }
    }
    
    // Play the card
    playCard(draggedCard);
}

