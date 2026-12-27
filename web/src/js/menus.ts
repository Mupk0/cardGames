// Menus: <details class="menu"> elements that close like a menu.

/** Closes the menu and returns the focus to its button. */
export function closeMenu(id: string): void {
  const menu = document.querySelector<HTMLDetailsElement>(`#${id}`);
  if (!menu?.open) return;
  menu.open = false;
  menu.querySelector("summary")?.focus();
}

export function initMenus(): void {
  const menus = [...document.querySelectorAll<HTMLDetailsElement>("details.menu")];
  document.addEventListener("pointerdown", (e) => {
    for (const menu of menus) {
      if (menu.open && !menu.contains(e.target as Node)) menu.open = false;
    }
  });
  for (const menu of menus) {
    menu.addEventListener("keydown", (e) => {
      if (e.key === "Escape") closeMenu(menu.id);
    });
  }
}
