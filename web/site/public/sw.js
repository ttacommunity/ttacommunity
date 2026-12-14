/* Service worker for TTA Pulse Web Push ready-check notifications. */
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

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const targetUrl = (event.notification.data && event.notification.data.url) || '/pulse/';
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if ('focus' in client && client.url.includes('/pulse')) {
          return client.focus();
        }
      }
      if (self.clients.openWindow) {
        return self.clients.openWindow(targetUrl);
      }
      return undefined;
    }),
  );
});
