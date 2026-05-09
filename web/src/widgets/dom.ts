/**
 * Thin DOM helpers — keeps `getElementById` noise out of feature modules.
 */

export function byId<T extends HTMLElement = HTMLElement>(id: string): T | null {
  return document.getElementById(id) as T | null;
}

export function requireById<T extends HTMLElement = HTMLElement>(id: string): T {
  const el = byId<T>(id);
  if (!el) {
    throw new Error(`Missing required element #${id}`);
  }
  return el;
}
