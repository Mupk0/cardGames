// The colour of the tables, which the player chooses in the settings. It is kept in the browser. The colours themselves
// are in styles.css; the table of Uno always has the color in play.

const STORAGE_KEY = "cardsgo_table_color";
const COLORS = ["green", "red", "blue", "yellow"];

function apply(saved: string | null): void {
  const color = saved && COLORS.includes(saved) ? saved : COLORS[0];
  document.documentElement.dataset.table = color;
  for (const button of document.querySelectorAll<HTMLElement>("button[data-table-color]")) {
    button.setAttribute("aria-pressed", String(button.dataset.tableColor === color));
  }
}

export function initTableColor(): void {
  apply(localStorage.getItem(STORAGE_KEY));
  document.querySelectorAll<HTMLElement>("button[data-table-color]").forEach((button) => {
    button.addEventListener("click", () => {
      const color = button.dataset.tableColor ?? "";
      localStorage.setItem(STORAGE_KEY, color);
      apply(color);
    });
  });
}
