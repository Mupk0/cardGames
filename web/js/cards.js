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
    // Format card values for display
    const valueMap = {
        'A': 'A',
        'J': 'J',
        'Q': 'Q',
        'K': 'K'
    };
    return valueMap[value] || value;
}

export function createCardElement(cardString, trumpSuit = null) {
    const { value, suit } = parseCard(cardString);
    const suitSymbol = getSuitSymbol(suit);
    const suitColor = getSuitColor(suit);
    const displayValue = formatCardValue(value);
    const isTrump = trumpSuit && suit === trumpSuit;

    const cardDiv = document.createElement("div");
    cardDiv.className = `card ${suitColor}`;
    if (isTrump) {
        cardDiv.classList.add("trump");
    }
    cardDiv.setAttribute("data-card", cardString);

    const valueEl = document.createElement("div");
    valueEl.className = "card-value";
    valueEl.textContent = displayValue;

    const suitEl = document.createElement("div");
    suitEl.className = "card-suit";
    suitEl.textContent = suitSymbol;

    cardDiv.appendChild(valueEl);
    cardDiv.appendChild(suitEl);

    // Add trump indicator
    if (isTrump) {
        const trumpBadge = document.createElement("div");
        trumpBadge.textContent = "★";
        trumpBadge.style.position = "absolute";
        trumpBadge.style.top = "2px";
        trumpBadge.style.right = "4px";
        trumpBadge.style.fontSize = "12px";
        trumpBadge.style.color = "#fbbf24";
        cardDiv.appendChild(trumpBadge);
    }

    return cardDiv;
}

export function createFaceDownCardElement() {
    const cardDiv = document.createElement("div");
    cardDiv.className = "card face-down";
    cardDiv.style.background = "linear-gradient(135deg, #1e40af 0%, #3b82f6 50%, #1e40af 100%)";
    cardDiv.style.border = "2px solid #1e3a8a";
    cardDiv.style.position = "relative";
    cardDiv.style.overflow = "hidden";
    
    // Create card back pattern
    const pattern = document.createElement("div");
    pattern.style.position = "absolute";
    pattern.style.width = "100%";
    pattern.style.height = "100%";
    pattern.style.backgroundImage = "repeating-linear-gradient(45deg, transparent, transparent 10px, rgba(255,255,255,0.1) 10px, rgba(255,255,255,0.1) 20px)";
    cardDiv.appendChild(pattern);
    
    // Add card back symbol/design
    const backSymbol = document.createElement("div");
    backSymbol.textContent = "🂠";
    backSymbol.style.position = "absolute";
    backSymbol.style.top = "50%";
    backSymbol.style.left = "50%";
    backSymbol.style.transform = "translate(-50%, -50%)";
    backSymbol.style.fontSize = "32px";
    backSymbol.style.opacity = "0.8";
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

