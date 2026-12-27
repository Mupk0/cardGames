// Card utilities module
// Handles card parsing, validation, and rendering

import { t } from "../i18n/i18n";
import { cardArt, suitIcon } from "./cardArt";
import { cardLabel } from "./gameUi/cardKeyboard";

/** Asks for a plain character: phones would otherwise draw suits as emoji. */
export const TEXT_STYLE = "\uFE0E";

// CardValueOrder maps card values to their numeric order for comparison (matches backend)
export const CardValueOrder: Record<string, number> = {
    "2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7, "8": 8, "9": 9,
    "10": 10, "J": 11, "Q": 12, "K": 13, "A": 14
};

export function parseCard(cardString: string): { value: string; suit: string } {
    // Card format: "AS", "10H", "KD", "2C", etc.
    const suit = cardString.slice(-1); // Last character
    const value = cardString.slice(0, -1); // Everything except last character
    return { value, suit };
}

const SUIT_ORDER = ["S", "H", "C", "D"]; // red and black in turn

/** For the hand: by suit and rank, with the trumps at the right edge. Does not change the original. */
export function sortCards(cards: string[], trumpSuit: string | null): string[] {
    const key = (card: string) => {
        const { value, suit } = parseCard(card);
        return (suit === trumpSuit ? SUIT_ORDER.length : SUIT_ORDER.indexOf(suit)) * 100 + (CardValueOrder[value] ?? 0);
    };
    return [...cards].sort((a, b) => key(a) - key(b));
}

export function getSuitSymbol(suit: string): string {
    const suits: Record<string, string> = {
        'S': '♠', // Spades
        'H': '♥', // Hearts
        'D': '♦', // Diamonds
        'C': '♣'  // Clubs
    };
    return suits[suit] || suit;
}

export function getSuitColor(suit: string): "red" | "black" {
    return (suit === 'H' || suit === 'D') ? 'red' : 'black';
}

/** The rank as it is printed on the card in the chosen language. */
export function formatCardValue(value: string): string {
    return value in FACE_RANKS ? t(`card.short.${value}`) : value;
}
const FACE_RANKS = { J: true, Q: true, K: true, A: true };

function part(className: string, text: string): HTMLDivElement {
    const el = document.createElement("div");
    el.className = className;
    el.textContent = text;
    return el;
}

/** The drawn sign of a suit, as large as the font size of the element. */
export function createSuitElement(tag: "div" | "span", className: string, suit: string): HTMLElement {
    const el = document.createElement(tag);
    el.className = className;
    el.setAttribute("data-suit", suit);
    el.innerHTML = suitIcon(suit);
    return el;
}

export function createCardElement(cardString: string, trumpSuit: string | null = null): HTMLDivElement {
    const { value, suit } = parseCard(cardString);

    const card = document.createElement("div");
    card.className = `card ${getSuitColor(suit)}`;
    card.classList.toggle("trump", suit === trumpSuit);
    card.setAttribute("data-card", cardString);
    card.setAttribute("role", "img");
    card.setAttribute("aria-label", cardLabel(cardString, trumpSuit));

    const index = part("card-index", "");
    index.append(part("card-value", formatCardValue(value)), createSuitElement("div", "card-suit", suit));
    const art = cardArt(value, suit);
    if (art) {
        const picture = part("card-art", "");
        picture.innerHTML = art; // our own drawing, nothing from the server gets into it
        card.append(index, picture);
    } else {
        card.append(index, createSuitElement("div", "card-suit-large", suit));
    }
    return card;
}

export function createFaceDownCardElement(): HTMLDivElement {
    const card = document.createElement("div");
    card.className = "card face-down";
    card.setAttribute("aria-hidden", "true");
    card.append(part("card-back", ""));
    return card;
}
