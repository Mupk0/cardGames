// Keeps the screen of a phone on during a game: a locked phone soon loses the connection.

let wanted = false;
let lock: WakeLockSentinel | null = null;
let requesting = false;

/** May be called again with the same value: a refusal, e.g. because of a low battery, is not asked about again. */
export function keepScreenOn(on: boolean): void {
  if (on === wanted) return;
  wanted = on;
  void update();
}

async function update(): Promise<void> {
  if (!wanted) {
    const old = lock;
    lock = null;
    await old?.release().catch(() => {});
    return;
  }
  // Absent without HTTPS and in old browsers
  if (lock || requesting || document.hidden || !navigator.wakeLock) return;
  requesting = true;
  try {
    const taken = await navigator.wakeLock.request("screen");
    taken.addEventListener("release", () => {
      if (lock === taken) lock = null;
    });
    lock = taken;
  } catch (e) {
    console.debug("The screen may turn off: " + e);
  } finally {
    requesting = false;
  }
  if (!wanted) await update(); // the game has ended meanwhile
}

/** The browser takes the lock away from a hidden page. */
export function initWakeLock(): void {
  document.addEventListener("visibilitychange", () => {
    if (wanted) void update();
  });
}
