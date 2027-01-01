import { formatNumber, t } from "../../../i18n/i18n";
import { setText, setVisible } from "../../dom";
import { focusHand } from "../../gameUi/cardKeyboard";
import { cancelRaise, chooseBet, raise } from "./moves";

/** The least that the slider changes the bet by. */
const SLIDER_STEP = 5;

export interface PokerHudSlice {
  stack: string;
  number: number;
  blinds: string;
  dealer: string;
  canMove: boolean;
  /** The result of a hand is shown, and the player can go on */
  canGoOn: boolean;
  toCall: number;
  canRaise: boolean;
  /** Nobody has bet in this round yet */
  first: boolean;
  /** The only bet that is possible, all in */
  onlyBet: number | null;
  raising: number | null;
}

/** The choice of a bet. `amount` is one of those that the buttons set. */
export interface PokerPanelSlice {
  min: number;
  max: number;
  /** For the buttons + and - */
  step: number;
  presets: { label: string; amount: number }[];
}

const BUTTONS = ["pokerFoldBtn", "pokerCheckBtn", "pokerCallBtn", "pokerRaiseBtn", "pokerBackBtn", "pokerBetBtn", "pokerNextBtn"] as const;

const allIn = (amount: number) => t("poker.allInFor", { chips: formatNumber(amount) });

/** The stack, the information about the game, and the buttons of the moves. */
export function patchPokerHud(slice: PokerHudSlice, max: number): void {
  const { canMove, toCall, canRaise, first, onlyBet, raising } = slice;
  setText("turnHint", slice.stack);
  setText("pokerNumber", String(slice.number));
  setText("pokerBlinds", slice.blinds);
  setText("pokerDealer", slice.dealer);

  const choosing = canMove && raising !== null;
  const visible: Record<(typeof BUTTONS)[number], boolean> = {
    pokerFoldBtn: canMove && !choosing && toCall > 0,
    pokerCheckBtn: canMove && !choosing && toCall === 0,
    pokerCallBtn: canMove && !choosing && toCall > 0,
    pokerRaiseBtn: canMove && !choosing && canRaise,
    pokerBackBtn: choosing,
    pokerBetBtn: choosing,
    pokerNextBtn: slice.canGoOn,
  };
  setText("pokerCallBtn", t("poker.callFor", { chips: formatNumber(toCall) }));
  setText("pokerRaiseBtn", onlyBet !== null ? allIn(onlyBet) : t(first ? "poker.betBtn" : "poker.raiseBtn"));
  if (raising !== null) {
    setText("pokerBetBtn", raising >= max ? allIn(raising) : t(first ? "poker.betFor" : "poker.raiseTo", { chips: formatNumber(raising) }));
  }
  const focused = document.activeElement?.id;
  for (const id of BUTTONS) setVisible(id, visible[id]);
  if (BUTTONS.some((id) => id === focused && !visible[id])) {
    if (focused === "pokerBackBtn" && visible.pokerRaiseBtn) document.getElementById("pokerRaiseBtn")?.focus({ preventScroll: true });
    else if (!choosing) focusHand();
  }
}

function button(className: string, text: string, onClick: () => void): HTMLButtonElement {
  const el = document.createElement("button");
  el.type = "button";
  el.className = `btn ${className}`;
  el.textContent = text;
  el.addEventListener("click", onClick);
  return el;
}

const slider = () => document.querySelector<HTMLInputElement>("#movePanel input");

/** Makes the panel when the player begins to choose, and removes it afterwards. */
export function patchPokerPanel(slice: PokerPanelSlice | null, current: () => number): void {
  const panel = document.getElementById("movePanel");
  if (!panel) return;
  document.getElementById("gameSection")?.classList.toggle("choosing-bet", !!slice); // the panel takes some place of the hand
  if (!slice) {
    const focused = panel.contains(document.activeElement);
    panel.replaceChildren();
    if (focused) (document.querySelector<HTMLElement>("#pokerRaiseBtn:not(.hidden)") ?? { focus: () => focusHand() }).focus();
    return;
  }
  const { min, max, step, presets } = slice;
  const quick = document.createElement("div");
  quick.className = "poker-presets";
  quick.append(...presets.map(({ label, amount }) => button("poker-panel__btn", label, () => chooseBet(amount))));

  // Counted in steps from the smallest bet, so that both ends can be reached
  const range = document.createElement("input");
  range.type = "range";
  range.min = "0";
  range.max = String(Math.ceil((max - min) / SLIDER_STEP));
  range.setAttribute("aria-label", t("poker.amount"));
  range.addEventListener("input", () => chooseBet(min + Number(range.value) * SLIDER_STEP));
  range.addEventListener("keydown", (e) => {
    if (e.key === "Enter") raise();
  });
  const change = (sign: number) => () => chooseBet(current() + sign * step);
  const less = button("poker-panel__btn poker-panel__step", "−", change(-1));
  less.setAttribute("aria-label", t("poker.less", { chips: formatNumber(step) }));
  const more = button("poker-panel__btn poker-panel__step", "+", change(1));
  more.setAttribute("aria-label", t("poker.more", { chips: formatNumber(step) }));
  const row = document.createElement("div");
  row.className = "poker-slider";
  row.append(less, range, more);
  panel.replaceChildren(quick, row);
  panel.onkeydown = (e) => {
    if (e.key === "Escape") cancelRaise();
  };
  range.focus({ preventScroll: true });
}

/** Puts the slider where the bet is: it may have been changed by a button. */
export function moveSlider(amount: number, min: number): void {
  const range = slider();
  if (!range) return;
  range.value = String(Math.ceil((amount - min) / SLIDER_STEP));
  range.setAttribute("aria-valuetext", formatNumber(amount));
  range.style.setProperty("--part", String(Number(range.value) / Math.max(1, Number(range.max))));
}
