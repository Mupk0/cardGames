// The parts of the page that every game has, but with other contents: the buttons of the moves, the panel with the
// information and the rules.

import { t } from "../../i18n/i18n";
import { setDialogOpen } from "../dom";
import { chosenModule, currentModule, type GameModule } from "../games";
import { state } from "../state";
import { focusHand } from "./cardKeyboard";
import { resetSliceCache } from "./sliceCache";

let shownKind = "";

/** An element whose text follows the language. */
function translated(tag: string, key: string, className = ""): HTMLElement {
  const el = document.createElement(tag);
  el.className = className;
  el.dataset.i18n = key;
  el.textContent = t(key);
  return el;
}

function infoItem({ id, label, mono }: GameModule["info"][number]): HTMLElement {
  const item = document.createElement("div");
  item.className = "info-item";
  const value = document.createElement("div");
  value.className = mono ? "info-value info-value--mono" : "info-value";
  value.id = id;
  value.textContent = "-";
  item.append(translated("div", label, "info-label"), value);
  return item;
}

function moveButton({ id, label, move, stays }: GameModule["buttons"][number]): HTMLElement {
  const button = translated("button", label, "hidden btn btn--action") as HTMLButtonElement;
  button.type = "button";
  button.id = id;
  button.dataset.move = "";
  button.addEventListener("click", () => {
    move();
    if (!stays) focusHand(); // the button is about to disappear
  });
  return button;
}

/** Puts the buttons and the information of the game on the page. Call before anything is shown in them. */
export function showGameParts(): void {
  const { kind, info, buttons, rated } = currentModule();
  if (kind === shownKind) return;
  shownKind = kind;
  document.getElementById("gameInfoContainer")?.replaceChildren(...info.map(infoItem));
  document.querySelectorAll("[data-move]").forEach((button) => button.remove());
  document.getElementById("moveButtons")?.prepend(...buttons.map(moveButton));
  const warning = document.getElementById("giveUpDialogText");
  if (warning) {
    warning.dataset.i18n = rated ? "game.giveUpConfirm.text" : "game.giveUpHint";
    warning.textContent = t(warning.dataset.i18n);
  }
  resetSliceCache(); // the new elements are empty, and the table is that of another game
}

/** The rules of the game on the table, or of the one chosen in the lobby. */
export function openRules(): void {
  const { rules } = state.gameState.open ? currentModule() : chosenModule();
  const sections = rules.flatMap((name) => [translated("h4", `${name}.title`), translated("p", `${name}.text`)]);
  document.getElementById("rulesText")?.replaceChildren(...sections);
  setDialogOpen("rulesDialog", true);
}
