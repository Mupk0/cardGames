import { setVisible } from "../dom";
import { focusHand } from "./cardKeyboard";

/** Shows or hides the button of a move. The focus of a button that disappears goes to the hand. */
export function showMoveButton(id: string, visible: boolean): void {
  const focused = !visible && document.activeElement?.id === id;
  setVisible(id, visible);
  if (focused) focusHand();
}
