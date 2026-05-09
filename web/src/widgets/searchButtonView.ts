/**
 * Search / cancel game button — visual state via CSS classes (no inline colors).
 */

const VARIANT_CLASSES = ["search-btn--default", "search-btn--cancel"] as const;

export interface SearchButtonState {
  text?: string;
  /** `default` = primary blue, `cancel` = danger red while searching */
  variant?: "default" | "cancel";
  hidden?: boolean;
}

export function applySearchButtonState(btn: HTMLButtonElement | null, opts: SearchButtonState): void {
  if (!btn) return;
  if (opts.text !== undefined) btn.textContent = opts.text;
  if (opts.variant !== undefined) {
    btn.classList.remove(...VARIANT_CLASSES);
    btn.classList.add(opts.variant === "cancel" ? "search-btn--cancel" : "search-btn--default");
  }
  if (opts.hidden === true) btn.classList.add("hidden");
  else if (opts.hidden === false) btn.classList.remove("hidden");
}
