// A notification of the system that a game has started, for a player who waits for it in another tab or app.
// It is off until the player turns it on in the settings.

import { t } from "../i18n/i18n";
import { showWarning } from "./notifications";

const STORAGE_KEY = "cardsgo_game_notice";
const TAG = "cardsgo-game";

/** Safari on iPhone has notifications only in the installed app. */
const supported = () => "Notification" in globalThis;
/** The permission can be taken back in the browser at any time. */
const isOn = () => supported() && Notification.permission === "granted" && localStorage.getItem(STORAGE_KEY) === "on";

export function renderNoticeButton(): void {
  const button = document.getElementById("gameNoticeBtn");
  button?.classList.toggle("hidden", !supported());
  button?.setAttribute("aria-pressed", String(isOn()));
}

export async function toggleGameNotice(): Promise<void> {
  if (isOn()) {
    localStorage.setItem(STORAGE_KEY, "off");
  } else if ((await Notification.requestPermission()) === "granted") {
    localStorage.setItem(STORAGE_KEY, "on");
  } else {
    showWarning(t("gameNotice.denied"), 6000);
  }
  renderNoticeButton();
}

/** Absent in development, and until the worker has been installed. */
async function worker(): Promise<ServiceWorkerRegistration | undefined> {
  const registration = await navigator.serviceWorker?.getRegistration();
  return registration?.active ? registration : undefined;
}

/** Does nothing if the player sees the page. */
export async function notifyGameStarted(): Promise<void> {
  if (!document.hidden || !isOn()) return;
  const title = t("gameNotice.title");
  const options = { body: t("gameNotice.text"), tag: TAG, icon: "./icons/icon-192.png" };
  try {
    const registration = await worker();
    // Chrome on Android shows notifications only from the worker, which also opens the page: see public/sw.js
    if (registration) return await registration.showNotification(title, options);
    const notice = new Notification(title, options);
    notice.onclick = () => {
      window.focus();
      notice.close();
    };
  } catch (e) {
    console.debug("No notification: " + e);
  }
}

async function closeNotices(): Promise<void> {
  if (document.hidden || !isOn()) return;
  const notices = (await (await worker())?.getNotifications({ tag: TAG })) ?? [];
  for (const notice of notices) notice.close();
}

export function initGameNotice(): void {
  renderNoticeButton();
  document.addEventListener("visibilitychange", () => void closeNotices().catch(() => {}));
}
