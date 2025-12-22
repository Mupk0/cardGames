// Card utilities module
// Handles card parsing, validation, and rendering

// CardValueOrder maps card values to their numeric order for comparison (matches backend)
export const CardValueOrder = {
    "2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7, "8": 8, "9": 9,
    "10": 10, "J": 11, "Q": 12, "K": 13, "A": 14
};

export function parseCard(cardString) {
    // Card format: "AS", "10H", "KD", "2C", etc.
    const suit = cardString.slice(-1); // Last character
    const value = cardString.slice(0, -1); // Everything except last character
    return { value, suit };
}

export function getSuitSymbol(suit) {
    const suits = {
        'S': '♠', // Spades
        'H': '♥', // Hearts
        'D': '♦', // Diamonds
        'C': '♣'  // Clubs
    };
    return suits[suit] || suit;
}

export function getSuitColor(suit) {
    return (suit === 'H' || suit === 'D') ? 'red' : 'black';
}

export function formatCardValue(value) {
    // Format card values for display using Russian Cyrillic letters
    const valueMap = {
        'A': 'Т', // Туз (Ace)
        'J': 'В', // Валет (Jack)
        'Q': 'Д', // Дама (Queen)
        'K': 'К'  // Король (King)
    };
    return valueMap[value] || value;
}

export function createCardElement(cardString, trumpSuit = null) {
    const { value, suit } = parseCard(cardString);
    const suitSymbol = getSuitSymbol(suit);
    const suitColor = getSuitColor(suit);
    const displayValue = formatCardValue(value);
    const isTrump = trumpSuit && suit === trumpSuit;
    const isNumeric = !['A', 'J', 'Q', 'K'].includes(value);
    const numericValue = isNumeric ? parseInt(value) : 0;

    const cardDiv = document.createElement("div");
    cardDiv.className = `card ${suitColor}`;
    if (isTrump) {
        cardDiv.classList.add("trump");
    }
    cardDiv.setAttribute("data-card", cardString);

    // Top-left value
    const valueEl = document.createElement("div");
    valueEl.className = "card-value card-value-top";
    valueEl.textContent = displayValue;
    cardDiv.appendChild(valueEl);

    // Top-left suit
    const suitEl = document.createElement("div");
    suitEl.className = "card-suit card-suit-top";
    suitEl.textContent = suitSymbol;
    cardDiv.appendChild(suitEl);

    // Bottom-right value (inverted/mirrored)
    const valueElBottom = document.createElement("div");
    valueElBottom.className = "card-value card-value-bottom";
    valueElBottom.textContent = displayValue;
    cardDiv.appendChild(valueElBottom);

    // Bottom-right suit (inverted/mirrored)
    const suitElBottom = document.createElement("div");
    suitElBottom.className = "card-suit card-suit-bottom";
    suitElBottom.textContent = suitSymbol;
    cardDiv.appendChild(suitElBottom);

    // Center content based on card type
    const centerContent = document.createElement("div");
    centerContent.className = "card-center-content";
    
    if (isNumeric && numericValue >= 2 && numericValue <= 10) {
        // For number cards (6-10), show suit symbols arranged on the card
        const symbolsContainer = document.createElement("div");
        symbolsContainer.className = "card-suit-symbols";
        
        // Arrange suit symbols in a pattern similar to Russian cards
        const symbols = [];
        for (let i = 0; i < numericValue; i++) {
            symbols.push(suitSymbol);
        }
        
        // Create a more natural arrangement
        symbolsContainer.style.display = "flex";
        symbolsContainer.style.flexWrap = "wrap";
        symbolsContainer.style.gap = "6px 8px";
        symbolsContainer.style.padding = "25px 15px";
        symbolsContainer.style.justifyContent = "center";
        symbolsContainer.style.alignContent = "center";
        symbolsContainer.style.width = "100%";
        symbolsContainer.style.height = "100%";
        symbolsContainer.style.boxSizing = "border-box";
        
        symbols.forEach(symbol => {
            const symbolEl = document.createElement("div");
            symbolEl.textContent = symbol;
            symbolEl.className = suitColor;
            symbolEl.style.fontSize = "16px";
            symbolEl.style.lineHeight = "1";
            symbolEl.style.width = "20px";
            symbolEl.style.textAlign = "center";
            symbolsContainer.appendChild(symbolEl);
        });
        
        centerContent.appendChild(symbolsContainer);
    } else if (value === 'A') {
        // For Aces, show large suit symbol in center
        const aceSymbol = document.createElement("div");
        aceSymbol.className = `card-ace-symbol ${suitColor}`;
        aceSymbol.textContent = suitSymbol;
        centerContent.appendChild(aceSymbol);
    } else {
        // For face cards (J, Q, K), show large suit symbol in center
        const faceSymbol = document.createElement("div");
        faceSymbol.className = `card-face-symbol ${suitColor}`;
        faceSymbol.textContent = suitSymbol;
        centerContent.appendChild(faceSymbol);
    }
    
    cardDiv.appendChild(centerContent);

    // Add trump indicator
    if (isTrump) {
        const trumpBadge = document.createElement("div");
        trumpBadge.className = "trump-badge";
        trumpBadge.textContent = "★";
        cardDiv.appendChild(trumpBadge);
    }

    return cardDiv;
}

export function createFaceDownCardElement() {
    const cardDiv = document.createElement("div");
    cardDiv.className = "card face-down";
    
    // Create card back pattern
    const pattern = document.createElement("div");
    pattern.className = "absolute";
    pattern.style.width = "100%";
    pattern.style.height = "100%";
    pattern.style.backgroundImage = "repeating-linear-gradient(45deg, transparent, transparent 10px, rgba(255,255,255,0.1) 10px, rgba(255,255,255,0.1) 20px)";
    cardDiv.appendChild(pattern);
    
    // Add card back symbol/design
    const backSymbol = document.createElement("div");
    backSymbol.className = "absolute flex flex-center";
    backSymbol.style.top = "50%";
    backSymbol.style.left = "50%";
    backSymbol.style.transform = "translate(-50%, -50%)";
    backSymbol.className += " text-3xl opacity-80";
    backSymbol.textContent = "🂠";
    cardDiv.appendChild(backSymbol);
    
    return cardDiv;
}

// canBeat checks if a defending card can beat an attacking card (matches backend logic)
export function canBeat(attackingCard, defendingCard, trumpSuit) {
    const attackParsed = parseCard(attackingCard);
    const defendParsed = parseCard(defendingCard);
    
    // Validate cards
    if (!attackParsed.suit || !defendParsed.suit || !attackParsed.value || !defendParsed.value) {
        return false;
    }
    
    // Validate card values exist
    const attackVal = CardValueOrder[attackParsed.value];
    const defendVal = CardValueOrder[defendParsed.value];
    if (attackVal === undefined || defendVal === undefined) {
        return false;
    }
    
    const attackingIsTrump = attackParsed.suit === trumpSuit;
    const defendingIsTrump = defendParsed.suit === trumpSuit;
    
    // Trump beats non-trump
    if (defendingIsTrump && !attackingIsTrump) {
        return true;
    }
    if (!defendingIsTrump && attackingIsTrump) {
        return false;
    }
    
    // Both are trump or both are non-trump
    if (attackingIsTrump && defendingIsTrump) {
        // Both trump: higher value wins (strictly greater)
        return defendVal > attackVal;
    }
    
    // Both non-trump: must be same suit and higher value
    if (attackParsed.suit !== defendParsed.suit) {
        return false;
    }
    
    // Same suit, non-trump: defending card must have strictly higher value
    return defendVal > attackVal;
}

// canBeatAnyAttackCard checks if a card can beat any of the undefended attack cards
export function canBeatAnyAttackCard(card, undefendedAttackCards, trumpSuit) {
    if (!undefendedAttackCards || undefendedAttackCards.length === 0) {
        return false;
    }
    
    return undefendedAttackCards.some(attackCard => {
        return canBeat(attackCard, card, trumpSuit);
    });
}

