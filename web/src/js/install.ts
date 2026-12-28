// Installation as an app. The browser says when it is possible; those that never do, such as Safari, have
// their own menu for it.

interface InstallPromptEvent extends Event {
  prompt(): Promise<unknown>;
}

let offer: InstallPromptEvent | null = null;

function setOffer(event: InstallPromptEvent | null): void {
  offer = event;
  document.getElementById("installBtn")?.classList.toggle("hidden", !offer);
}

/** Call at once and not after the page has loaded: the offer comes only once. */
export function initInstall(): void {
  window.addEventListener("beforeinstallprompt", (event) => {
    event.preventDefault(); // no banner of the browser over the game: there is a button in the settings
    setOffer(event as InstallPromptEvent);
  });
  window.addEventListener("appinstalled", () => setOffer(null));
}

export function install(): void {
  void offer?.prompt();
  setOffer(null); // it works only once; the browser may send another one
}

/** The worker only shows a page of our own when there is no network, see public/sw.js. */
export function registerServiceWorker(): void {
  // Absent without HTTPS. A failure does not matter for the game
  navigator.serviceWorker?.register("./sw.js").catch((e) => console.warn("No service worker:", e));
}
