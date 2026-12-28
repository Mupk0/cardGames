import en from "../locales/en.json";
import ru from "../locales/ru.json";

export type LocaleCode = "en" | "ru";

const STORAGE_KEY = "cardsgo_locale";

const catalogs: Record<LocaleCode, Record<string, string>> = {
  en: en as Record<string, string>,
  ru: ru as Record<string, string>,
};

let currentLocale: LocaleCode = "en";
let messages: Record<string, string> = catalogs.en;

let localeChangeHandler: (() => void) | null = null;

export function setLocaleChangeHandler(handler: (() => void) | null): void {
  localeChangeHandler = handler;
}

function parseLocaleParam(): LocaleCode | null {
  const q = new URLSearchParams(window.location.search).get("lang")?.toLowerCase();
  if (q === "ru" || q === "en") {
    return q;
  }
  return null;
}

function readStoredLocale(): LocaleCode | null {
  const s = localStorage.getItem(STORAGE_KEY)?.toLowerCase();
  if (s === "ru" || s === "en") {
    return s;
  }
  return null;
}

/** The first of the languages preferred in the browser that the game speaks. */
export function browserLocale(languages: readonly string[]): LocaleCode {
  const known = languages.map((tag) => tag.toLowerCase().split("-")[0]).find((code) => code in catalogs);
  return (known as LocaleCode | undefined) ?? "en";
}

export function getLocale(): LocaleCode {
  return currentLocale;
}

function interpolate(template: string, vars?: Record<string, string | number>): string {
  if (!vars) {
    return template;
  }
  let out = template;
  for (const [k, v] of Object.entries(vars)) {
    out = out.split(`{{${k}}}`).join(String(v));
  }
  return out;
}

/** Whether there is a text for the key. */
export function hasMessage(key: string): boolean {
  return Object.hasOwn(messages, key) || Object.hasOwn(catalogs.en, key);
}

/** Resolve string for key in current locale, falling back to English catalog, then the key. */
export function t(key: string, vars?: Record<string, string | number>): string {
  const raw = messages[key] ?? catalogs.en[key] ?? key;
  return interpolate(raw, vars);
}

/** A number of cards with the right form of the word: "1 карта", "2 карты", "6 карт". */
export function cardCount(n: number): string {
  return plural("cards", n);
}

/** The same for points: "21 очко", "22 очка", "20 очков". */
export function pointCount(n: number): string {
  return plural("points", n);
}

function plural(word: string, n: number): string {
  const form = new Intl.PluralRules(currentLocale).select(n);
  return t(`${word}.${form === "one" || form === "few" ? form : "many"}`, { n });
}

/** Map server phase id to a display label. */
export function tPhase(phase: string | null | undefined): string {
  if (!phase) {
    return "-";
  }
  const k = `game.phase.${phase}`;
  const resolved = messages[k] ?? catalogs.en[k];
  if (resolved) {
    return resolved;
  }
  return phase;
}

export function applyDomI18n(root: ParentNode = document): void {
  root.querySelectorAll("[data-i18n]").forEach((node) => {
    const el = node as HTMLElement;
    const key = el.dataset.i18n;
    if (!key) {
      return;
    }
    el.textContent = t(key);
  });

  root.querySelectorAll("[data-i18n-placeholder]").forEach((node) => {
    const el = node as HTMLInputElement | HTMLTextAreaElement;
    const key = el.dataset.i18nPlaceholder;
    if (!key || !("placeholder" in el)) {
      return;
    }
    el.placeholder = t(key);
  });

  root.querySelectorAll("[data-i18n-title]").forEach((node) => {
    const el = node as HTMLElement;
    const key = el.dataset.i18nTitle;
    if (!key) {
      return;
    }
    el.title = t(key);
  });

  root.querySelectorAll("[data-i18n-aria-label]").forEach((node) => {
    const el = node as HTMLElement;
    const key = el.dataset.i18nAriaLabel;
    if (!key) {
      return;
    }
    el.setAttribute("aria-label", t(key));
  });

  const titleEl = document.querySelector("title[data-i18n]");
  if (titleEl && titleEl instanceof HTMLTitleElement) {
    const key = titleEl.dataset.i18n;
    if (key) {
      titleEl.textContent = t(key);
    }
  }
}

function syncLocaleButtons(): void {
  document.querySelectorAll<HTMLElement>("[data-locale]").forEach((button) => {
    button.setAttribute("aria-pressed", String(button.dataset.locale === currentLocale));
  });
}

export function setLocale(code: LocaleCode): void {
  if (!(code in catalogs)) {
    return;
  }
  currentLocale = code;
  messages = catalogs[code];
  localStorage.setItem(STORAGE_KEY, code);
  document.documentElement.lang = code;
  applyDomI18n();
  syncLocaleButtons();
  localeChangeHandler?.();
}

export function initI18n(): void {
  const fromUrl = parseLocaleParam();
  if (fromUrl) {
    localStorage.setItem(STORAGE_KEY, fromUrl);
  }
  currentLocale = fromUrl ?? readStoredLocale() ?? browserLocale(navigator.languages);
  messages = catalogs[currentLocale];
  document.documentElement.lang = currentLocale;
  applyDomI18n();
  syncLocaleButtons();
}
