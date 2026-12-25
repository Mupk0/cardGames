// The menu of the game: a <details> that closes like a menu.

function menu(): HTMLDetailsElement | null {
  return document.getElementById("gameMenu") as HTMLDetailsElement | null;
}

/** Closes the menu and returns the focus to its button. */
export function closeGameMenu(): void {
  const el = menu();
  if (!el?.open) return;
  el.open = false;
  el.querySelector("summary")?.focus();
}

export function initGameMenu(): void {
  document.addEventListener("pointerdown", (e) => {
    const el = menu();
    if (el?.open && !el.contains(e.target as Node)) el.open = false;
  });
  menu()?.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeGameMenu();
  });
}
