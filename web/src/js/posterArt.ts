import type { GameModule } from "./games";

/** Puts the picture of a poster into its box. */
export function drawPicture(box: HTMLElement, picture: GameModule["result"]["won"], createCard: GameModule["createCard"]): void {
  const isDrawing = typeof picture === "function";
  box.classList.toggle("poster-art--cards", !isDrawing);
  if (isDrawing) box.innerHTML = picture(); // our own, nothing from the server gets into it
  else box.replaceChildren(...picture.map(createCard));
}
