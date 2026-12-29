// Shows offline.html instead of the error of the browser when the game is opened without a network.
// Nothing else is kept: the page must always be fresh, and a game needs the server anyway.
// It also brings the player back to the game from a notification: see src/js/gameNotice.ts.

// The address of the game, "/" or a path such as "/games/". Everything is next to this file
const BASE = new URL("./", self.location).pathname;
// The caches are shared by all pages of the site: ours are only those with this name
const CACHES = `cardsgo-offline ${BASE} `;
const CACHE = `${CACHES}4`; // change the number together with the files
const PAGE = `${BASE}offline.html`;
const FILES = [PAGE, `${BASE}offline.css`, `${BASE}icons/icon-192.png`];

self.addEventListener("install", (event) => {
  event.waitUntil(caches.open(CACHE).then((cache) => cache.addAll(FILES)));
  self.skipWaiting();
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches.keys().then((names) =>
      Promise.all(names.filter((name) => name.startsWith(CACHES) && name !== CACHE).map((name) => caches.delete(name)))
    )
  );
});

self.addEventListener("fetch", (event) => {
  const { request } = event;
  if (request.mode === "navigate") {
    event.respondWith(fetch(request).catch(() => caches.match(PAGE)));
  } else if (request.method === "GET" && FILES.includes(new URL(request.url).pathname)) {
    event.respondWith(fetch(request).catch(() => caches.match(request)));
  }
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((pages) => {
      const page = pages.find(({ url }) => new URL(url).pathname.startsWith(BASE));
      return page ? page.focus() : self.clients.openWindow(BASE);
    })
  );
});
