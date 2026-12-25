// Playing cards from the keyboard: the hand is one Tab stop, the arrow keys move between cards.

import { t } from "../../i18n/i18n";

/** Index of the card to focus after a key press, or null if the key does not move the focus. */
export function nextCardIndex(key: string, index: number, count: number): number | null {
  if (count === 0) return null;
  switch (key) {
    case "ArrowRight":
    case "ArrowDown":
      return (index + 1) % count;
    case "ArrowLeft":
    case "ArrowUp":
      return (index - 1 + count) % count;
    case "Home":
      return 0;
    case "End":
      return count - 1;
    default:
      return null;
  }
}

function setCurrent(cards: HTMLElement[], index: number): void {
  cards.forEach((card, i) => (card.tabIndex = i === index ? 0 : -1));
}

/** Makes the cards act as buttons. Enter and Space do the same as a click. */
function makeOperable(cards: HTMLElement[], current: number, onEscape?: () => void): void {
  setCurrent(cards, current);
  cards.forEach((card, i) => {
    card.setAttribute("role", "button");
    card.onkeydown = (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        if (!e.repeat) card.click();
        return;
      }
      if (e.key === "Escape" && onEscape) {
        onEscape();
        return;
      }
      const next = nextCardIndex(e.key, i, cards.length);
      if (next !== null) {
        e.preventDefault();
        setCurrent(cards, next);
        cards[next].focus();
      }
    };
  });
}

function handCards(): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>("#hand .card")];
}

/**
 * Rebuilds the hand and keeps the focus in it: on the same card, or on the one that took its place if
 * the card has been played.
 */
export function keepHandFocus(rebuild: () => void): void {
  const before = handCards();
  const focused = before.findIndex((card) => card === document.activeElement);
  const current = Math.max(0, before.findIndex((card) => card.tabIndex === 0));
  const code = before[current]?.dataset.card;

  rebuild();

  const cards = handCards();
  if (cards.length === 0) return;
  const same = cards.findIndex((card) => card.dataset.card === code);
  const index = same >= 0 ? same : Math.min(current, cards.length - 1);
  makeOperable(cards, index);
  if (focused >= 0) cards[index].focus({ preventScroll: true });
}

/** Moves the focus to the hand, e.g. when the button that had it disappears; to the given card if it is there. */
export function focusHand(card?: string): void {
  const cards = handCards();
  const index = cards.findIndex((el) => el.dataset.card === card);
  if (index >= 0) setCurrent(cards, index);
  document.querySelector<HTMLElement>('#hand .card[tabindex="0"]')?.focus({ preventScroll: true });
}

let cancelChoice: (() => void) | null = null;

/** Makes a card on the table a button, which can also be pressed from the keyboard. */
export function makeCardButton(card: HTMLElement, label: string, onPress: () => void): void {
  makeOperable([card], 0);
  card.setAttribute("aria-label", label);
  card.title = label;
  card.onclick = onPress;
}

/** Lets the player choose which of the attack cards to beat, with a click or from the keyboard. */
export function chooseAttackCard(card: string, attackCards: string[], onChoice: (attackCard: string) => void): void {
  cancelChoice?.();
  const targets = [...document.querySelectorAll<HTMLElement>("#tableCards [data-attack-card]")].filter((el) =>
    attackCards.includes(el.dataset.attackCard ?? "")
  );
  if (targets.length === 0) return;
  const chosen = handCards().find((el) => el.dataset.card === card);

  const finish = () => {
    cancelChoice = null;
    chosen?.classList.remove("hand-card--chosen");
    for (const el of targets) {
      el.classList.remove("target-choice");
      el.setAttribute("role", "img");
      el.removeAttribute("tabindex");
      el.onclick = null;
      el.onkeydown = null;
    }
    focusHand(card);
  };
  cancelChoice = finish;

  chosen?.classList.add("hand-card--chosen");
  makeOperable(targets, 0, finish);
  for (const el of targets) {
    el.classList.add("target-choice");
    el.onclick = () => {
      finish();
      onChoice(el.dataset.attackCard ?? "");
    };
  }
  targets[0].focus({ preventScroll: true });
}

/** Text for screen readers, e.g. "10 of hearts, trump". */
export function cardLabel(card: string, trumpSuit: string | null): string {
  const suit = card.slice(-1);
  const value = card.slice(0, -1);
  const rank = /\d/.test(value) ? value : t(`card.rank.${value}`);
  const name = t("card.name", { rank, suit: t(`card.suit.${suit}`) });
  return suit === trumpSuit ? t("card.trump", { card: name }) : name;
}
