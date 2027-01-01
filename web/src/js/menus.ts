// Menus: <details class="menu"> elements that close like a menu.

import { measureBar } from "./dom";

/** Closes the open menu, if there is one, and returns the focus to its button. */
export function closeMenu(): void {
  const menu = document.querySelector<HTMLDetailsElement>("details.menu[open]");
  if (!menu) return;
  menu.open = false;
  menu.querySelector("summary")?.focus();
}

/** Marks the page while the player uses a mouse or a finger. Browsers show the returned focus to them too. */
function watchPointer(): void {
  const root = document.documentElement;
  document.addEventListener("pointerdown", () => root.toggleAttribute("data-pointer", true), true);
  document.addEventListener("keydown", () => root.toggleAttribute("data-pointer", false), true);
}

export function initMenus(): void {
  watchPointer();
  const menus = [...document.querySelectorAll<HTMLDetailsElement>("details.menu")];
  document.addEventListener("pointerdown", (e) => {
    for (const menu of menus) {
      // What is dimmed around an open menu belongs to the element itself
      if (menu.open && (e.target === menu || !menu.contains(e.target as Node))) menu.open = false;
    }
  });
  window.addEventListener("resize", measureBar);
  document.querySelectorAll(".menu__close").forEach((button) => button.addEventListener("click", closeMenu));
  for (const menu of menus) {
    menu.addEventListener("toggle", measureBar);
    menu.addEventListener("keydown", (e) => {
      if (e.key === "Escape") closeMenu();
    });
  }
}
