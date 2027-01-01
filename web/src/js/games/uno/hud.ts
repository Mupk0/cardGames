import { cardCount } from "../../../i18n/i18n";
import { setText } from "../../dom";
import { showMoveButton } from "../../gameUi/moveButton";
import { colorName } from "./card";

export interface UnoHudSlice {
  hint: string;
  color: string;
  deckSize: number;
  canDraw: boolean;
  canKeep: boolean;
  /** A color is being chosen */
  canCancel: boolean;
}

/** The hint, the information about the game, and the buttons of the moves. */
export function patchUnoHud({ hint, color, deckSize, canDraw, canKeep, canCancel }: UnoHudSlice): void {
  setText("turnHint", hint);
  setText("unoColor", colorName(color));
  setText("deckSize", cardCount(deckSize));
  showMoveButton("drawCardBtn", canDraw);
  showMoveButton("keepCardBtn", canKeep);
  showMoveButton("unoCancelBtn", canCancel);
}
