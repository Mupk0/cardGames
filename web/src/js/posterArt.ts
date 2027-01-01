import { aceSign, figure } from "./cardArt";
import type { GameModule } from "./games";

/** Puts the picture of a poster into its box. */
export function drawPicture(box: HTMLElement, picture: GameModule["result"]["won"], createCard: GameModule["createCard"]): void {
  const isDrawing = typeof picture === "function";
  box.classList.toggle("poster-art--cards", !isDrawing);
  if (isDrawing) box.innerHTML = picture(); // our own, nothing from the server gets into it
  else box.replaceChildren(...picture.map(createCard));
}

/** Markup of four small posters, one of every game: what the game is, before one of them is chosen. */
export const fourPosters = () =>
  [["durak", figure("K")], ["twenty_one", figure("Q")], ["uno", figure("J")], ["poker", aceSign("S")]]
    .map(([kind, art]) => `<div data-kind="${kind}">${art}</div>`)
    .join("");

/** The pictures that never change. */
export function drawFixedPictures(): void {
  const pictures = {
    menuArt: figure("J"),
    upgradeArt: figure("Q"),
    otherTabArt: figure("K") + figure("K"),
    settingsArt: fourPosters(),
  };
  for (const [id, art] of Object.entries(pictures)) {
    const box = document.getElementById(id);
    if (box) box.innerHTML = art; // our own, nothing from the server gets into it
  }
}
