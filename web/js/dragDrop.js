// Drag and Drop module
// Handles drag-and-drop functionality for cards

import { state } from './state.js';
import { playCard } from './game.js';
import { canBeatAnyAttackCard, canBeat, parseCard } from './cards.js';
import { showWarning } from './notifications.js';
import { renderGame } from './render.js';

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
        const dragStartHandler = (e) => handleDragStart(e, card);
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
function handleDragStart(e, card) {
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
    // Only allow for attack cards, not defending cards
    const isDefender = state.gameState.defenderId === state.playerId;
    const isCurrentPlayer = state.gameState.currentPlayer === state.playerId;
    const isMyDefendTurn = isDefender && isCurrentPlayer;
    
    // Don't show board highlight for defending cards
    if (isMyDefendTurn) {
        e.preventDefault();
        e.dataTransfer.dropEffect = 'none';
        return;
    }
    
    e.preventDefault();
    // No visual feedback - removed per user request
}

/**
 * Handle drag leave event
 */
function handleDragLeave(e) {
    // No visual feedback - removed per user request
}

/**
 * Handle drop event
 */
function handleDrop(e) {
    // Check if drop happened on an attack card - if so, let the attack card handler process it
    // Check both target and currentTarget, and also check if we're inside a droppable zone
    const target = e.target;
    const currentTarget = e.currentTarget;
    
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
        
        if (droppableAttackCard) {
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
    
    // Only allow attack cards to be dropped on the board
    // Defending cards must be dropped directly on attack cards
    // But only show this warning if we're NOT dropping on an attack card (already checked above)
    if (isMyDefendTurn) {
        showWarning("Drop defending cards directly on attack cards");
        // Restore card visibility if validation fails
        if (draggedCardElement) {
            draggedCardElement.style.opacity = '';
            draggedCardElement.style.visibility = '';
        }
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
                showWarning(`You cannot attack with more cards than the defender has (${defenderHandSize} cards)`);
                // Restore card visibility if validation fails
                if (draggedCardElement) {
                    draggedCardElement.style.opacity = '';
                    draggedCardElement.style.visibility = '';
                }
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
                showWarning("You can only select cards with the same value (rank) as existing attack cards");
                // Restore card visibility if validation fails
                if (draggedCardElement) {
                    draggedCardElement.style.opacity = '';
                    draggedCardElement.style.visibility = '';
                }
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
export function handleDropOnAttackCard(attackCard, e) {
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
        showWarning("Not your turn to defend");
        if (draggedCardElement) {
            draggedCardElement.style.opacity = '';
            draggedCardElement.style.visibility = '';
        }
        return;
    }
    
    if (state.gameState.finished) {
        showWarning("Game is finished");
        if (draggedCardElement) {
            draggedCardElement.style.opacity = '';
            draggedCardElement.style.visibility = '';
        }
        return;
    }
    
    if (!state.gameState.hand.includes(draggedCard)) {
        showWarning("You don't have this card");
        if (draggedCardElement) {
            draggedCardElement.style.opacity = '';
            draggedCardElement.style.visibility = '';
        }
        return;
    }
    
    // Check if this attack card is already defended
    const tableCards = state.gameState.tableCards || {};
    if (tableCards[attackCard]) {
        showWarning("This attack card is already defended");
        if (draggedCardElement) {
            draggedCardElement.style.opacity = '';
            draggedCardElement.style.visibility = '';
        }
        return;
    }
    
    // Validate that the card can beat this specific attack card
    const canBeatThis = canBeat(attackCard, draggedCard, state.gameState.trumpSuit);
    if (!canBeatThis) {
        showWarning("This card cannot beat the attack card");
        if (draggedCardElement) {
            draggedCardElement.style.opacity = '';
            draggedCardElement.style.visibility = '';
        }
        return;
    }
    
    // Get the attack card element to animate to
    // e.currentTarget is the attack card element (where the drop handler is attached)
    const attackCardEl = e.currentTarget;
    const pairWrapper = attackCardEl.closest('.table-card-pair');
    const droppableAttackCard = attackCard; // The attack card string value
    
    // Call playCard immediately with the correct parameters
    playCard(draggedCard, droppableAttackCard);
    
    // Create animated card that flies from hand to board
    if (draggedCardElement && attackCardEl && pairWrapper) {
        // Get positions - use the original card position before it was hidden
        // Since the card is hidden, we need to get its position from before drag started
        // Or we can use the drag image position, but it's easier to calculate from the hand container
        const handContainer = document.getElementById('hand');
        const handCards = handContainer?.querySelectorAll('.card');
        let draggedRect = null;
        
        // Try to find the card in hand to get its position
        if (handCards) {
            for (const cardEl of handCards) {
                if (cardEl.getAttribute('data-card') === draggedCard) {
                    // Temporarily show it to get position
                    const wasHidden = cardEl.style.opacity === '0' || cardEl.style.visibility === 'hidden';
                    if (wasHidden) {
                        cardEl.style.opacity = '1';
                        cardEl.style.visibility = 'visible';
                    }
                    draggedRect = cardEl.getBoundingClientRect();
                    if (wasHidden) {
                        cardEl.style.opacity = '0';
                        cardEl.style.visibility = 'hidden';
                    }
                    break;
                }
            }
        }
        
        // Fallback: use the dragged card element's last known position
        if (!draggedRect && draggedCardElement) {
            // Restore visibility temporarily to get position
            const wasHidden = draggedCardElement.style.opacity === '0';
            if (wasHidden) {
                draggedCardElement.style.opacity = '1';
                draggedCardElement.style.visibility = 'visible';
            }
            draggedRect = draggedCardElement.getBoundingClientRect();
            if (wasHidden) {
                draggedCardElement.style.opacity = '0';
                draggedCardElement.style.visibility = 'hidden';
            }
        }
        
        if (draggedRect) {
            const targetRect = attackCardEl.getBoundingClientRect();
            
            // Create a clone of the card for animation
            const animatedCard = draggedCardElement.cloneNode(true);
            animatedCard.style.position = 'fixed';
            animatedCard.style.left = `${draggedRect.left}px`;
            animatedCard.style.top = `${draggedRect.top}px`;
            animatedCard.style.width = `${draggedRect.width}px`;
            animatedCard.style.height = `${draggedRect.height}px`;
            animatedCard.style.zIndex = '10000';
            animatedCard.style.opacity = '1';
            animatedCard.style.visibility = 'visible';
            animatedCard.style.pointerEvents = 'none';
            animatedCard.style.transition = 'all 0.3s cubic-bezier(0.4, 0, 0.2, 1)';
            document.body.appendChild(animatedCard);
            
            // Force reflow
            void animatedCard.offsetWidth;
            
            // Animate to target position
            requestAnimationFrame(() => {
                animatedCard.style.left = `${targetRect.left}px`;
                animatedCard.style.top = `${targetRect.top + targetRect.height * 0.5}px`; // Position for defending card (50% down)
                animatedCard.style.transform = 'scale(1)';
                
                // After animation completes, update state and remove animated card
                setTimeout(() => {
                    // Optimistically update table cards to show defending card immediately
                    if (!state.gameState.tableCards) {
                        state.gameState.tableCards = {};
                    }
                    state.gameState.tableCards[attackCard] = draggedCard;
                    
                    // Remove card from hand
                    const cardIndex = state.gameState.hand.indexOf(draggedCard);
                    if (cardIndex > -1) {
                        state.gameState.hand.splice(cardIndex, 1);
                    }
                    
                    // Remove animated card
                    if (animatedCard.parentNode) {
                        animatedCard.parentNode.removeChild(animatedCard);
                    }
                    
                    // Re-render to show the card on the board
                    renderGame();
                }, 300); // Match animation duration
            });
        } else {
            // Can't get position for animation, use fallback (no animation)
            if (!state.gameState.tableCards) {
                state.gameState.tableCards = {};
            }
            state.gameState.tableCards[attackCard] = draggedCard;
            
            // Remove card from hand
            const cardIndex = state.gameState.hand.indexOf(draggedCard);
            if (cardIndex > -1) {
                state.gameState.hand.splice(cardIndex, 1);
            }
            
            // Re-render immediately
            renderGame();
        }
    } else {
        // Fallback: just update state without animation
        if (!state.gameState.tableCards) {
            state.gameState.tableCards = {};
        }
        state.gameState.tableCards[attackCard] = draggedCard;
        
        // Remove card from hand
        const cardIndex = state.gameState.hand.indexOf(draggedCard);
        if (cardIndex > -1) {
            state.gameState.hand.splice(cardIndex, 1);
        }
        
        // Re-render immediately
        renderGame();
    }
}

