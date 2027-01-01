// The parts of the page that every game has, but with other contents: the buttons of the moves, the panel with the
// information and the rules.

import { t } from "../../i18n/i18n";
import { setDialogOpen, setText } from "../dom";
import { posterTitle } from "../gameChoice";
import { currentModule, type GameModule, shownModule } from "../games";
import { drawPoster } from "../lobbyView";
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

function infoItem({ id, label }: GameModule["info"][number]): HTMLElement {
  const item = document.createElement("div");
  item.className = "info-item";
  const value = document.createElement("div");
  value.className = "info-value";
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
  const { kind, info, buttons } = currentModule();
  if (kind === shownKind) return;
  shownKind = kind;
  document.getElementById("gameInfoContainer")?.replaceChildren(...info.map(infoItem));
  document.querySelectorAll("[data-move]").forEach((button) => button.remove());
  document.getElementById("moveButtons")?.prepend(...buttons.map(moveButton));
  for (const id of ["tableNote", "movePanel"]) document.getElementById(id)?.replaceChildren(); // not every game has them
  resetSliceCache(); // the new elements are empty, and the table is that of another game
}

/** The cards of a section of the rules, or the square with the time. They only repeat the text. */
function rulePicture(section: string, { rulePictures, createCard }: GameModule): HTMLElement[] {
  const picture = rulePictures[section];
  const box = document.createElement("div");
  box.setAttribute("aria-hidden", "true");
  if (section.endsWith(".time")) {
    box.className = "rules__time";
    box.textContent = "16";
    return [box];
  }
  if (!picture) return [];
  box.className = "rules__cards";
  box.append(
    ...picture.cards.map((card, i) => {
      const item = document.createElement("figure");
      const note = document.createElement("figcaption");
      note.textContent = picture.notes?.[i] ?? "";
      item.append(createCard(card), note);
      return item;
    }),
  );
  return [box];
}

/** The rules of the game on the table, or of the one chosen in the lobby. */
export function openRules(): void {
  const module = shownModule();
  const sections = module.rules.map((name) => {
    const section = document.createElement("section");
    section.append(translated("h4", `${name}.title`, "poster-title"), translated("p", `${name}.text`), ...rulePicture(name, module));
    return section;
  });
  document.getElementById("rulesText")?.replaceChildren(...sections);
  setText("rulesGame", posterTitle(module));
  const poster = document.getElementById("rulesPoster");
  if (poster) poster.dataset.kind = module.kind;
  const art = document.getElementById("rulesArt");
  if (art) drawPoster(art, module);
  setDialogOpen("rulesDialog", true);
  document.getElementById("rulesDialog")?.scrollTo(0, 0);
}
