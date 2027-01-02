/* Service worker: shows the site's push notifications and opens what a clicked one is about. */
// It caches nothing, so a new version takes over at once, open tabs included, rather than waiting for every tab to close.
self.addEventListener('install', (event) => event.waitUntil(self.skipWaiting()));
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));

self.addEventListener('push', (event) => {
  const data = { title: 'Through the Ages Community', body: '', tag: 'ttac', url: '/', urgent: false };
  if (event.data) {
    try {
      const parsed = event.data.json();
      for (const key of ['title', 'body', 'tag', 'url']) {
        if (parsed && typeof parsed[key] === 'string') data[key] = parsed[key];
      }
      data.urgent = Boolean(parsed && parsed.urgent === true);
    } catch {
      // A push that is not JSON shows the site's own title.
    }
  }
  event.waitUntil(
    self.registration.showNotification(data.title, {
      body: data.body,
      icon: '/icon-192.png',
      badge: '/favicon.png',
      tag: data.tag,
      renotify: true,
      requireInteraction: data.urgent,
      data: { url: data.url },
      navigate: addressOf(data.url).href,
    }),
  );
});

/* The address a notification opens: the one it is about, on this site only; the front page otherwise. */
function addressOf(given) {
  const home = new URL('/', self.location.origin);
  if (typeof given !== 'string') return home;
  try {
    const target = new URL(given, self.location.origin);
    return target.origin === self.location.origin ? target : home;
  } catch {
    return home;
  }
}

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const target = addressOf(event.notification.data && event.notification.data.url);
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        const at = new URL(client.url);
        if ('focus' in client && at.pathname === target.pathname && at.search === target.search) {
          // The same page for another part of it, such as a player's game: focused, then moved there.
          if (at.hash === target.hash || !('navigate' in client)) return client.focus();
          return client.focus().then(() => client.navigate(target.href));
        }
      }
      return self.clients.openWindow ? self.clients.openWindow(target.href) : undefined;
    }),
  );
});
