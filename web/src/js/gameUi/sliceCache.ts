// Slice-level memoization for selective DOM patches.
//
// Each `patch*FromSlice` function in this folder rebuilds its subtree from a plain
// data slice. When two consecutive renders produce the same slice, the resulting
// DOM is identical and we can skip the rebuild — avoiding `innerHTML = ""`,
// re-creating card elements, and re-attaching drag handlers.
//
// Usage:
//   const slice = buildSlice(state);
//   if (shouldApplySlice("hud", slice)) {
//       patchGameHudFromSlice(slice);
//   }
//
// Reset the cache whenever the underlying DOM may have been replaced behind our
// back (logout, manual remount). Otherwise a stale cache entry could cause us to
// skip a needed rebuild.
//
// The hash is a stable JSON serialization with sorted object keys, so payloads
// that differ only in key insertion order are treated as equal. Server messages
// in this app currently preserve key order, but stable hashing keeps the cache
// robust against minor wire-format reshuffles.

const lastHash = new Map<string, string>();

/**
 * Stable JSON-like serialization.
 * - Object keys are sorted alphabetically at every level.
 * - `undefined` values inside objects are skipped (matches `JSON.stringify`).
 * - `undefined` array entries become `"null"` (matches `JSON.stringify`).
 * - Non-plain values (functions, symbols) collapse to `JSON.stringify`'s output.
 */
function stableStringify(value: unknown): string {
  if (value === null || typeof value !== "object") {
    return JSON.stringify(value) ?? "null";
  }

  if (Array.isArray(value)) {
    const parts: string[] = [];
    for (const entry of value) {
      parts.push(entry === undefined ? "null" : stableStringify(entry));
    }
    return "[" + parts.join(",") + "]";
  }

  const obj = value as Record<string, unknown>;
  const keys = Object.keys(obj).sort();
  const parts: string[] = [];
  for (const key of keys) {
    const v = obj[key];
    if (v === undefined) continue;
    parts.push(JSON.stringify(key) + ":" + stableStringify(v));
  }
  return "{" + parts.join(",") + "}";
}

/**
 * Returns `true` iff the slice differs from the last one stored under `key`.
 * On a hit the cache is updated, so repeated calls with equal content return
 * `false` without re-hashing twice.
 */
export function shouldApplySlice(key: string, slice: unknown): boolean {
  const hash = stableStringify(slice);
  if (lastHash.get(key) === hash) {
    return false;
  }
  lastHash.set(key, hash);
  return true;
}

/** Forget all cached hashes. Call when the DOM is wiped or a session ends. */
export function resetSliceCache(): void {
  lastHash.clear();
}

/** Forget a single cached hash. Useful when only one subtree was remounted. */
export function invalidateSlice(key: string): void {
  lastHash.delete(key);
}
