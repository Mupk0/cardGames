/**
 * Vanilla UI building blocks. Prefer importing from `../widgets` in new code
 * so DOM helpers and card visuals stay in one discoverable layer (easier eventual Vue extraction).
 */
export { byId, requireById } from "./dom";
export { applySearchButtonState, type SearchButtonState } from "./searchButtonView";
export {
  createCardElement,
  createFaceDownCardElement,
  getSuitSymbol,
  getSuitColor,
  parseCard,
  canBeat,
  canBeatAnyAttackCard,
  CardValueOrder,
} from "../js/cards";
