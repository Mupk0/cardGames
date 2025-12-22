// Rendering module
// Handles all UI rendering functions

import { state } from './state.js';
import { log } from './utils.js';
import { 
    createCardElement, 
    createFaceDownCardElement, 
    getSuitSymbol, 
    getSuitColor,
    parseCard,
    canBeatAnyAttackCard
} from './cards.js';
import { updateGameTimeDisplay } from './timers.js';
import { playCard } from './game.js';
import { showWarning } from './notifications.js';
import { withErrorBoundary } from './errorHandler.js';
import { makeCardDraggable, reinitDropZone, handleDropOnAttackCard } from './dragDrop.js';

// Helper function to calculate player role and turn status
function getPlayerTurnStatus() {
    // Safety check - ensure state and gameState exist
    if (!state || !state.gameState) {
        return { isAttacker: false, isDefender: false, isCurrentPlayer: false, isMyAttackTurn: false, isMyDefendTurn: false };
    }
    
    const isAttacker = state.gameState.attackerId === state.playerId;
    const isDefender = state.gameState.defenderId === state.playerId;
    const isCurrentPlayer = state.gameState.currentPlayer === state.playerId;
    const isMyAttackTurn = isAttacker && isCurrentPlayer;
    const isMyDefendTurn = isDefender && isCurrentPlayer;
    
    return { isCurrentPlayer, isMyAttackTurn, isMyDefendTurn };
}

// Helper function to style a card element with consistent dimensions
function styleCardElement(cardEl, useTableSize = false) {
    if (useTableSize) {
        cardEl.classList.add("card-styled-table");
    } else {
        cardEl.classList.add("card-styled");
    }
}

// Helper function to create trump container label (removed - no label needed)
function createTrumpLabel() {
    // Return empty div - labels removed per user request
    return document.createElement("div");
}

// Helper function to create trump card container
function createTrumpContainer() {
    const trumpContainer = document.createElement("div");
    trumpContainer.className = "trump-container";
    
    const trumpLabel = createTrumpLabel();
    trumpContainer.appendChild(trumpLabel);
    
    if (state.gameState.trumpCard) {
        const trumpCardEl = createCardElement(state.gameState.trumpCard, state.gameState.trumpSuit);
        trumpCardEl.classList.add("trump-card-display");
        
        // Check if trump card has been dealt (deck is empty, meaning trump card is no longer in deck)
        const trumpCardDealt = state.gameState.deckSize === 0;
        if (trumpCardDealt) {
            trumpCardEl.classList.add("trump-card-dealt");
            trumpCardEl.title = "Trump card has been dealt";
        }
        
        trumpContainer.appendChild(trumpCardEl);
    } else if (state.gameState.trumpSuit) {
        const trumpCardEl = document.createElement("div");
        trumpCardEl.className = "card trump trump-card-placeholder";
        
        const trumpValue = document.createElement("div");
        trumpValue.className = "card-value trump-value";
        trumpValue.textContent = "★";
        
        const trumpSuitEl = document.createElement("div");
        trumpSuitEl.className = "card-suit trump-suit-large";
        trumpSuitEl.textContent = getSuitSymbol(state.gameState.trumpSuit);
        const suitColor = getSuitColor(state.gameState.trumpSuit);
        trumpSuitEl.classList.add(suitColor === 'red' ? 'red' : 'black');
        
        trumpCardEl.appendChild(trumpValue);
        trumpCardEl.appendChild(trumpSuitEl);
        trumpContainer.appendChild(trumpCardEl);
    }
    
    return trumpContainer;
}

// Wrap renderGame with error boundary
const renderGameInternal = () => {
    // Safety check - ensure state and gameState exist
    if (!state || !state.gameState) {
        console.warn('State or gameState is undefined in renderGame');
        return;
    }
    
    // Calculate player turn status once at the beginning
    const { isCurrentPlayer, isMyAttackTurn, isMyDefendTurn } = getPlayerTurnStatus();
    
    // Use beaten cards snapshot if we're showing beaten cards, otherwise use current tableCards
    const tableCardsToRender = state.gameState.showBeatenCards && state.gameState.beatenCardsSnapshot 
        ? state.gameState.beatenCardsSnapshot 
        : state.gameState.tableCards;
    
    const hasCommittedCards = tableCardsToRender && Object.keys(tableCardsToRender).length > 0;
    const hasPendingAttacks = state.gameState.pendingAttacks && state.gameState.pendingAttacks.length > 0;

    // Update round (just show current round, no limit)
    document.getElementById("round").textContent = 
        `Round ${state.gameState.round + 1}`;

    // Update deck size
    const deckSizeEl = document.getElementById("deckSize");
    if (state.gameState.deckSize !== undefined) {
        deckSizeEl.textContent = `${state.gameState.deckSize} cards`;
    } else {
        deckSizeEl.textContent = "-";
    }

    // Update current player
    const currentPlayerEl = document.getElementById("currentPlayer");
    if (state.gameState.currentPlayer === state.playerId) {
        currentPlayerEl.textContent = "You (Your Turn!)";
        currentPlayerEl.style.color = "#10b981";
    } else {
        // Find username for current player
        const currentPlayer = state.gameState.players.find(p => p.id === state.gameState.currentPlayer);
        const displayName = currentPlayer ? (currentPlayer.username || state.gameState.currentPlayer) : state.gameState.currentPlayer;
        currentPlayerEl.textContent = displayName || "Waiting...";
        currentPlayerEl.style.color = "#f59e0b";
    }

    // Update trump suit
    const trumpSuitEl = document.getElementById("trumpSuit");
    if (state.gameState.trumpSuit) {
        const suitSymbol = getSuitSymbol(state.gameState.trumpSuit);
        const suitColor = getSuitColor(state.gameState.trumpSuit);
        trumpSuitEl.textContent = suitSymbol;
        trumpSuitEl.className = `card-suit ${suitColor}`;
    } else {
        trumpSuitEl.textContent = "-";
    }

    // Update phase
    const phaseEl = document.getElementById("gamePhase");
    phaseEl.className = "info-value";
    if (state.gameState.phase) {
        phaseEl.textContent = state.gameState.phase;
        // Color code phase
        if (state.gameState.phase === "attack") {
            phaseEl.classList.add("phase-attack");
        } else if (state.gameState.phase === "defend") {
            phaseEl.classList.add("phase-defend");
        } else if (state.gameState.phase === "pickup") {
            phaseEl.classList.add("phase-pickup");
        }
    } else {
        phaseEl.textContent = "-";
    }

    // Update attacker
    const attackerEl = document.getElementById("attacker");
    attackerEl.className = "info-value";
    if (state.gameState.attackerId) {
        const attacker = state.gameState.players.find(p => p.id === state.gameState.attackerId);
        const attackerName = attacker ? (attacker.username || state.gameState.attackerId) : state.gameState.attackerId;
        attackerEl.textContent = state.gameState.attackerId === state.playerId ? "You" : attackerName;
        if (state.gameState.attackerId === state.playerId) {
            attackerEl.classList.add("current-player");
        } else {
            attackerEl.classList.add("attacker");
        }
    } else {
        attackerEl.textContent = "-";
    }

    // Update defender
    const defenderEl = document.getElementById("defender");
    defenderEl.className = "info-value";
    if (state.gameState.defenderId) {
        const defender = state.gameState.players.find(p => p.id === state.gameState.defenderId);
        const defenderName = defender ? (defender.username || state.gameState.defenderId) : state.gameState.defenderId;
        defenderEl.textContent = state.gameState.defenderId === state.playerId ? "You" : defenderName;
        if (state.gameState.defenderId === state.playerId) {
            defenderEl.classList.add("current-player");
        } else {
            defenderEl.classList.add("defender");
        }
    } else {
        defenderEl.textContent = "-";
    }
    
    // Update game time
    updateGameTimeDisplay();

    // Show/hide Pick Up button
    const pickUpBtn = document.getElementById("pickUpBtn");
    const pickUpHint = document.getElementById("pickUpHint");
    
    if (isMyDefendTurn && hasCommittedCards && !state.gameState.finished) {
        pickUpBtn.style.display = "inline-block";
        pickUpHint.style.display = "block";
        if (state.gameState.phase === "pickup") {
            pickUpHint.textContent = "You can't defend. Click 'Pick Up Cards' to take all cards from the board.";
        } else {
            pickUpHint.textContent = "You can pick up all cards from the board instead of defending.";
        }
    } else {
        pickUpBtn.style.display = "none";
        pickUpHint.style.display = "none";
    }

    // Update game status
    const statusEl = document.getElementById("gameStatus");
    const giveUpBtn = document.getElementById("giveUpBtn");
    statusEl.className = "info-value";
    if (state.gameState.finished) {
        statusEl.textContent = state.gameState.winner === state.playerId ? "You Lost (Durak) 😔" : "You Won! 🏆";
        if (state.gameState.winner === state.playerId) {
            statusEl.classList.add("status-lost");
        } else {
            statusEl.classList.add("status-won");
        }
        if (giveUpBtn) {
            giveUpBtn.disabled = true;
        }
    } else {
        statusEl.textContent = "In Progress";
        statusEl.classList.add("status-progress");
        if (giveUpBtn) {
            giveUpBtn.disabled = false;
        }
    }

    // Update board: Show both pending attacks and committed cards together
    const tableCardsContainer = document.getElementById("tableCardsContainer");
    const tableCardsEl = document.getElementById("tableCards");
    if (tableCardsEl) {
        tableCardsEl.innerHTML = "";
        // Ensure drop zone is set up after clearing (element still exists, just children cleared)
        reinitDropZone();
    }
    
    // Always show board (it now includes deck and trump card)
    tableCardsContainer.style.display = "block";
    
    // Create deck and trump card section at the top of the board
    const deckTrumpSection = document.createElement("div");
    deckTrumpSection.className = "deck-trump-section";
    deckTrumpSection.style.position = "relative";
    deckTrumpSection.style.display = "flex";
    deckTrumpSection.style.justifyContent = "center";
    deckTrumpSection.style.alignItems = "center";
    deckTrumpSection.style.marginBottom = "20px";
    deckTrumpSection.style.padding = "15px";
    deckTrumpSection.style.background = "transparent";
    deckTrumpSection.style.border = "none";
    deckTrumpSection.style.minHeight = "140px"; // Ensure enough space for trump card underneath
    
    // Deck visualization (face-down card stack)
    const deckContainer = document.createElement("div");
    deckContainer.className = "deck-container";
    deckContainer.style.position = "relative";
    deckContainer.style.zIndex = "10"; // Deck on top
    
    // Deck label removed per user request
    
    const deckCardStack = document.createElement("div");
    deckCardStack.className = "deck-card-stack";
    
    // Create stacked face-down cards effect
    const deckSize = state.gameState.deckSize || 0;
    if (deckSize > 0) {
        const cardsToShow = Math.min(3, deckSize);
        for (let i = 0; i < cardsToShow; i++) {
            const faceDownCard = createFaceDownCardElement();
            faceDownCard.style.position = i === 0 ? "relative" : "absolute";
            faceDownCard.style.top = i === 0 ? "0" : `${i * 2}px`;
            faceDownCard.style.left = i === 0 ? "0" : `${i * 2}px`;
            faceDownCard.style.width = "70px";
            faceDownCard.style.height = "100px";
            faceDownCard.style.zIndex = cardsToShow - i;
            deckCardStack.appendChild(faceDownCard);
        }
        
        const deckSizeLabel = document.createElement("div");
        deckSizeLabel.textContent = `${deckSize}`;
        deckSizeLabel.style.position = "absolute";
        deckSizeLabel.style.top = "50%";
        deckSizeLabel.style.left = "50%";
        deckSizeLabel.style.transform = "translate(-50%, -50%)";
        deckSizeLabel.style.color = "#e2e8f0";
        deckSizeLabel.style.fontSize = "18px";
        deckSizeLabel.style.fontWeight = "bold";
        deckSizeLabel.style.zIndex = "10";
        deckSizeLabel.style.textShadow = "0 0 4px rgba(0, 0, 0, 0.8)";
        deckCardStack.appendChild(deckSizeLabel);
    } else {
        const emptyDeck = document.createElement("div");
        emptyDeck.style.width = "70px";
        emptyDeck.style.height = "100px";
        emptyDeck.style.border = "2px dashed #475569";
        emptyDeck.style.borderRadius = "8px";
        emptyDeck.style.display = "flex";
        emptyDeck.style.alignItems = "center";
        emptyDeck.style.justifyContent = "center";
        emptyDeck.style.color = "#64748b";
        emptyDeck.style.fontSize = "12px";
        emptyDeck.textContent = "Empty";
        deckCardStack.appendChild(emptyDeck);
    }
    
    deckContainer.appendChild(deckCardStack);
    deckTrumpSection.appendChild(deckContainer);
    
    // Trump card visualization - positioned underneath the deck, sliding out to the right
    if (state.gameState.trumpCard || state.gameState.trumpSuit) {
        const trumpContainer = createTrumpContainer();
        trumpContainer.style.position = "absolute";
        // Position relative to deck center, offset to right and down to show card sliding out
        trumpContainer.style.left = "50%";
        trumpContainer.style.top = "50%";
        // Combine translation (positioning) with rotation (from CSS)
        trumpContainer.style.transform = "translate(calc(-50% + 50px), calc(-50% + 25px)) rotate(-5deg)";
        trumpContainer.style.zIndex = "1"; // Behind the deck
        deckTrumpSection.appendChild(trumpContainer);
    }
    
    tableCardsEl.appendChild(deckTrumpSection);
    
    // Show game cards section if there are pending attacks, committed cards, or if it's defender's turn
    const shouldShowGameCards = hasPendingAttacks || hasCommittedCards || isMyDefendTurn;
    
    if (shouldShowGameCards) {
        if (isMyDefendTurn && hasCommittedCards) {
            log(`🛡️ Defender turn: Showing ${Object.keys(tableCardsToRender).length} attack card(s) on board`);
        }
        
        // Show pending attacks first (if any) - no labels or borders
        if (hasPendingAttacks) {
            log(`📋 Displaying ${state.gameState.pendingAttacks.length} pending attack card(s) on board`);
            const pendingSection = document.createElement("div");
            pendingSection.style.marginBottom = "20px";
            pendingSection.style.padding = "15px";
            pendingSection.style.background = "transparent";
            pendingSection.style.border = "none";
            
            const pendingCardsContainer = document.createElement("div");
            pendingCardsContainer.style.display = "flex";
            pendingCardsContainer.style.flexWrap = "wrap";
            pendingCardsContainer.style.gap = "15px";
            pendingCardsContainer.style.justifyContent = "center";
            pendingCardsContainer.style.marginLeft = "15px";
            
            state.gameState.pendingAttacks.forEach(card => {
                const cardEl = createCardElement(card, state.gameState.trumpSuit);
                styleCardElement(cardEl, true); // Use table size
                pendingCardsContainer.appendChild(cardEl);
            });
            
            pendingSection.appendChild(pendingCardsContainer);
            tableCardsEl.appendChild(pendingSection);
        }
        
        // Show committed cards on board (attack/defend pairs) - defending cards above attacking cards
        if (hasCommittedCards) {
            const committedSection = document.createElement("div");
            committedSection.style.marginTop = hasPendingAttacks ? "20px" : "0";
            committedSection.style.padding = "15px";
            committedSection.style.background = "transparent";
            committedSection.style.border = "none";
            
            const committedCardsContainer = document.createElement("div");
            committedCardsContainer.style.display = "flex";
            committedCardsContainer.style.flexWrap = "wrap";
            committedCardsContainer.style.gap = "15px";
            committedCardsContainer.style.justifyContent = "center";
            committedCardsContainer.style.alignItems = "flex-start";
            committedCardsContainer.style.marginRight = "20px"; // Move cards right by 20px
            
            // Log for debugging
            if (state.gameState.showBeatenCards) {
                log(`🎴 Rendering ${Object.keys(tableCardsToRender).length} beaten card pairs from snapshot`);
            }
            
            Object.entries(tableCardsToRender).forEach(([attackCard, defendCard]) => {
                const pairWrapper = document.createElement("div");
                pairWrapper.className = "table-card-pair";
                pairWrapper.style.position = "relative";
                pairWrapper.style.display = "flex";
                pairWrapper.style.flexDirection = "column";
                pairWrapper.style.alignItems = "center";
                pairWrapper.style.justifyContent = "flex-start";
                
                // Attack card at the bottom
                const attackCardEl = createCardElement(attackCard, state.gameState.trumpSuit);
                styleCardElement(attackCardEl, true); // Use table size
                pairWrapper.appendChild(attackCardEl);
                
                // Defending card on top, overlapping the attacking card (moved down another 50%)
                if (defendCard) {
                    const defendCardEl = createCardElement(defendCard, state.gameState.trumpSuit);
                    styleCardElement(defendCardEl, true); // Use table size
                    defendCardEl.style.position = "absolute";
                    defendCardEl.style.zIndex = "2"; // Ensure defending card is on top
                    // Position to overlap the attacking card (moved down another 50% from previous position)
                    // Move down by 50% of card height (50px for 100px card)
                    defendCardEl.style.top = "50%";
                    pairWrapper.appendChild(defendCardEl);
                }
                
                // Make attack card droppable if it's undefended and it's defender's turn
                if (!defendCard) {
                    const isDefender = state.gameState.defenderId === state.playerId;
                    const isCurrentPlayer = state.gameState.currentPlayer === state.playerId;
                    const isMyDefendTurn = isDefender && isCurrentPlayer;
                    
                    if (isMyDefendTurn && !state.gameState.finished) {
                        // Add highlight class to the pair wrapper to show drop zone area
                        pairWrapper.classList.add("droppable-attack-zone");
                        attackCardEl.classList.add("droppable-attack-card");
                        attackCardEl.setAttribute("data-attack-card", attackCard);
                        attackCardEl.draggable = false;
                        
                        // Store handlers to avoid duplicates
                        if (!attackCardEl._dropHandlersAdded) {
                            // Add drop zone handlers
                            const dragoverHandler = (e) => {
                                // Always allow dragover and show visual feedback
                                e.preventDefault();
                                e.stopPropagation();
                                e.dataTransfer.dropEffect = 'move';
                                attackCardEl.classList.add("drag-over-attack");
                                // Also enhance the pair wrapper highlight
                                pairWrapper.classList.add("drag-over-zone");
                            };
                            
                            const dragleaveHandler = (e) => {
                                // Only remove highlight if we're actually leaving the attack card
                                // Check if relatedTarget is not a child of the attack card
                                if (!attackCardEl.contains(e.relatedTarget)) {
                                    attackCardEl.classList.remove("drag-over-attack");
                                    pairWrapper.classList.remove("drag-over-zone");
                                }
                            };
                            
                            const dropHandler = (e) => {
                                e.preventDefault();
                                e.stopPropagation();
                                attackCardEl.classList.remove("drag-over-attack");
                                pairWrapper.classList.remove("drag-over-zone");
                                handleDropOnAttackCard(attackCard, e);
                            };
                            
                            attackCardEl.addEventListener("dragover", dragoverHandler);
                            attackCardEl.addEventListener("dragleave", dragleaveHandler);
                            attackCardEl.addEventListener("drop", dropHandler);
                            
                            // Store handlers for cleanup if needed
                            attackCardEl._dropHandlersAdded = true;
                            attackCardEl._dragoverHandler = dragoverHandler;
                            attackCardEl._dragleaveHandler = dragleaveHandler;
                            attackCardEl._dropHandler = dropHandler;
                        }
                    }
                }
                
                committedCardsContainer.appendChild(pairWrapper);
            });
            
            committedSection.appendChild(committedCardsContainer);
            tableCardsEl.appendChild(committedSection);
        }
        
        // End Turn button visibility is now handled by state observers in uiStateObservers.js
        // No need to manually update it here
        
        if (hasPendingAttacks) {
            log(`✅ Board visible with ${state.gameState.pendingAttacks.length} pending attack(s): ${state.gameState.pendingAttacks.join(", ")}`);
        }
    }

    // Update hand
    const handEl = document.getElementById("hand");
    handEl.innerHTML = "";
    
    if (state.gameState.hand.length === 0) {
        handEl.innerHTML = "<div style='color: #94a3b8;'>No cards</div>";
    } else {
        // Use the already calculated turn status from the top of the function
        state.gameState.hand.forEach(card => {
            // Skip cards that are already in pending attacks
            if (state.gameState.pendingAttacks && state.gameState.pendingAttacks.includes(card)) {
                return; // Don't render cards that are already pending
            }
            
            const cardDiv = createCardElement(card, state.gameState.trumpSuit);
            
            // Check if card can be selected based on attack rules
            let canSelect = false;
            if (isMyAttackTurn) {
                    const allAttackCards = [
                        ...(state.gameState.pendingAttacks || []),
                        ...Object.keys(tableCardsToRender || {})
                    ];
                
                if (allAttackCards.length === 0) {
                    canSelect = true;
                } else {
                    const cardValue = parseCard(card).value;
                    canSelect = allAttackCards.some(attackCard => {
                        const attackValue = parseCard(attackCard).value;
                        return attackValue === cardValue;
                    });
                }
                } else if (isMyDefendTurn) {
                    const undefendedAttackCards = Object.entries(tableCardsToRender || {})
                        .filter(([_, defendCard]) => !defendCard)
                        .map(([attackCard]) => attackCard);
                
                if (undefendedAttackCards.length > 0) {
                    const canBeatAny = canBeatAnyAttackCard(card, undefendedAttackCards, state.gameState.trumpSuit);
                    if (canBeatAny) {
                        canSelect = true;
                    } else {
                        canSelect = false;
                        cardDiv.style.opacity = "0.3";
                        cardDiv.style.filter = "grayscale(70%)";
                        cardDiv.style.cursor = "not-allowed";
                    }
                } else {
                    canSelect = true;
                }
            }
            
            if (!canSelect && (isMyAttackTurn || isMyDefendTurn)) {
                if (!cardDiv.style.opacity || cardDiv.style.opacity === "1") {
                    cardDiv.style.opacity = "0.5";
                }
                if (!cardDiv.style.cursor || cardDiv.style.cursor !== "not-allowed") {
                    cardDiv.style.cursor = "not-allowed";
                }
            }
            
            if (!isMyAttackTurn && !isMyDefendTurn || state.gameState.finished) {
                cardDiv.classList.add("disabled");
            }
            
            // Make card draggable if it can be selected
            makeCardDraggable(cardDiv, card, canSelect, isMyAttackTurn, isMyDefendTurn);
            
            cardDiv.onclick = () => {
                if ((isMyAttackTurn || isMyDefendTurn) && !state.gameState.finished && canSelect) {
                    playCard(card);
                } else if (isMyAttackTurn && !canSelect) {
                    showWarning("You can only select cards with the same value (rank) as existing attack cards");
                } else if (isMyDefendTurn && !canSelect) {
                    showWarning("This card cannot beat any of the attack cards");
                }
            };
            handEl.appendChild(cardDiv);
        });
    }
};

// Export wrapped version with error boundary
export const renderGame = withErrorBoundary(renderGameInternal, 'GameRenderer');

const renderOpponentsHandsInternal = () => {
    // Safety check - ensure state and gameState exist
    if (!state || !state.gameState) {
        console.warn('State or gameState is undefined in renderOpponentsHands');
        return;
    }
    
    const opponentsContainer = document.getElementById("opponentsContainer");
    if (!opponentsContainer) return;
    
    opponentsContainer.innerHTML = "";
    
    if (!state.gameState.players || state.gameState.players.length === 0) {
        return;
    }
    
    // Filter out the current player
    const opponents = state.gameState.players.filter(p => p.id !== state.playerId);
    
    if (opponents.length === 0) {
        opponentsContainer.classList.add("hidden");
        return;
    }
    
    opponentsContainer.classList.remove("hidden");
    
    opponents.forEach(opponent => {
        const opponentDiv = document.createElement("div");
        opponentDiv.style.marginBottom = "20px";
        opponentDiv.style.padding = "15px";
        opponentDiv.style.background = "#0f172a";
        opponentDiv.style.borderRadius = "8px";
        opponentDiv.style.border = "1px solid #334155";
        opponentDiv.style.textAlign = "center";
        
        // Opponent name and card count
        const opponentHeader = document.createElement("div");
        opponentHeader.style.display = "flex";
        opponentHeader.style.justifyContent = "center";
        opponentHeader.style.alignItems = "center";
        opponentHeader.style.gap = "10px";
        opponentHeader.style.marginBottom = "10px";
        
        const opponentName = document.createElement("div");
        opponentName.style.fontWeight = "bold";
        opponentName.style.color = "#e2e8f0";
        opponentName.textContent = opponent.username || opponent.id;
        
        const cardCount = document.createElement("div");
        cardCount.style.color = "#94a3b8";
        cardCount.style.fontSize = "14px";
        let handSize = opponent.hand_size !== undefined ? opponent.hand_size : 0;
        
        // If this opponent is the attacker and has pending attacks, subtract those from displayed hand size
        if (state.gameState.attackerId === opponent.id && state.gameState.pendingAttacks && state.gameState.pendingAttacks.length > 0) {
            handSize = Math.max(0, handSize - state.gameState.pendingAttacks.length);
        }
        
        cardCount.textContent = `(${handSize} card${handSize !== 1 ? 's' : ''})`;
        
        opponentHeader.appendChild(opponentName);
        opponentHeader.appendChild(cardCount);
        opponentDiv.appendChild(opponentHeader);
        
        // Face-down cards
        const cardsContainer = document.createElement("div");
        cardsContainer.className = "hand-container";
        cardsContainer.style.display = "flex";
        cardsContainer.style.flexWrap = "wrap";
        cardsContainer.style.gap = "8px";
        cardsContainer.style.justifyContent = "center";
        
        const displayedHandSize = handSize;
        for (let i = 0; i < displayedHandSize; i++) {
            const faceDownCard = createFaceDownCardElement();
            faceDownCard.style.width = "70px";
            faceDownCard.style.height = "100px";
            faceDownCard.style.cursor = "default";
            faceDownCard.style.pointerEvents = "none";
            cardsContainer.appendChild(faceDownCard);
        }
        
        opponentDiv.appendChild(cardsContainer);
        opponentsContainer.appendChild(opponentDiv);
    });
};

// Export wrapped version with error boundary
export const renderOpponentsHands = withErrorBoundary(renderOpponentsHandsInternal, 'OpponentsHandsRenderer');

