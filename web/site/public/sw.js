/* Service worker: shows the site's push notifications and opens what a clicked one is about. */
self.addEventListener('push', (event) => {
  let data = { title: '⚡ TTA Pulse Ready-Check Open', body: 'Confirm you are ready for the upcoming slot!', url: '/pulse/' };
  if (event.data) {
    try {
      const parsed = event.data.json();
      if (parsed && typeof parsed.title === 'string') data.title = parsed.title;
      if (parsed && typeof parsed.body === 'string') data.body = parsed.body;
      if (parsed && typeof parsed.url === 'string') data.url = parsed.url;
    } catch {
      // Fall back to default notification text.
    }
  }
  event.waitUntil(
    self.registration.showNotification(data.title, {
      body: data.body,
      icon: '/favicon.png',
      badge: '/favicon.png',
      tag: 'ttac-pulse-ready-check',
      renotify: true,
      requireInteraction: true,
      data: { url: data.url },
    }),
  );
});

/* The address a notification opens: its own, on this site only; the front page otherwise. */
function addressOf(notification) {
  const home = new URL('/', self.location.origin);
  const given = notification.data && notification.data.url;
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
  const target = addressOf(event.notification);
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if ('focus' in client && new URL(client.url).pathname === target.pathname) {
          return client.focus();
        }
      }
      return self.clients.openWindow ? self.clients.openWindow(target.href) : undefined;
    }),
  );
});
