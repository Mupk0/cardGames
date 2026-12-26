// The light and the dark theme. Until the player chooses one in their menu, the game follows the system.
// public/theme.js sets the first theme before the page is drawn: keep the key and the rule the same there.

export type ThemeChoice = "system" | "light" | "dark";

const STORAGE_KEY = "cardsgo_theme";
/** The background of the page, for the bars of the browser and the system. */
const BAR_COLORS = { light: "#f1f5f2", dark: "#0c2a20" };

const systemIsLight = () => window.matchMedia("(prefers-color-scheme: light)");

export function themeChoice(): ThemeChoice {
  const saved = localStorage.getItem(STORAGE_KEY);
  return saved === "light" || saved === "dark" ? saved : "system";
}

function render(): void {
  const choice = themeChoice();
  const theme = choice === "system" ? (systemIsLight().matches ? "light" : "dark") : choice;
  document.documentElement.dataset.theme = theme;
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", BAR_COLORS[theme]);
  document.querySelectorAll<HTMLElement>("[data-theme-choice]").forEach((button) => {
    button.setAttribute("aria-pressed", String(button.dataset.themeChoice === choice));
  });
}

export function setTheme(choice: ThemeChoice): void {
  localStorage.setItem(STORAGE_KEY, choice);
  render();
}

export function initTheme(): void {
  render();
  systemIsLight().addEventListener("change", render);
  document.querySelectorAll<HTMLElement>("[data-theme-choice]").forEach((button) => {
    button.addEventListener("click", () => setTheme(button.dataset.themeChoice as ThemeChoice));
  });
}
