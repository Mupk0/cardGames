import { cardCount } from "../../../i18n/i18n";
import { setText, setVisible } from "../../dom";
import { focusHand } from "../../gameUi/cardKeyboard";
import { colorName } from "./card";

export interface UnoHudSlice {
  hint: string;
  color: string;
  deckSize: number;
  canDraw: boolean;
  canKeep: boolean;
}

function showButton(id: string, visible: boolean): void {
  const focused = !visible && document.activeElement?.id === id;
  setVisible(id, visible);
  if (focused) focusHand();
}

/** The hint, the information about the game, and the buttons of the moves. */
export function patchUnoHud({ hint, color, deckSize, canDraw, canKeep }: UnoHudSlice): void {
  setText("turnHint", hint);
  setText("unoColor", colorName(color));
  setText("deckSize", cardCount(deckSize));
  showButton("drawCardBtn", canDraw);
  showButton("keepCardBtn", canKeep);
}
