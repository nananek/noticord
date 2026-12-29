/* noticord Service Worker: Web Push の受信と通知クリック処理 */

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));

self.addEventListener('push', (event) => {
  // iOS は push 受信時に必ず1件通知を出さないと購読を剥奪する。
  // データ欠落・パース失敗でも確実に showNotification を呼べるよう全体を try で包む。
  const show = async () => {
    let data = { title: 'noticord', body: '', url: '/' };
    try {
      if (event.data) {
        try { data = Object.assign(data, event.data.json()); }
        catch (_) { data.body = event.data.text(); }
      }
    } catch (_) { /* 取り出し失敗時もフォールバック通知を出す */ }

    const options = {
      body: data.body || 'New notification',
      icon: '/icon.svg',
      badge: '/icon.svg',
      tag: data.tag || 'noticord',
      data: { url: data.url || '/' },
      renotify: true,
      // iOS でロック画面に残りやすくするため timestamp を付与。
      timestamp: Date.now(),
    };
    try {
      await self.registration.showNotification(data.title || 'noticord', options);
    } catch (_) {
      // 最低限のフォールバック(購読剥奪を避けるため必ず1件出す)。
      await self.registration.showNotification('noticord', { body: 'New notification', icon: '/icon.svg' });
    }
  };
  event.waitUntil(show());
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const targetUrl = (event.notification.data && event.notification.data.url) || '/';
  // URL から ?c=<channel>&m=<message> を抽出して、既存ウィンドウに切替を伝える。
  let channel = '';
  let message = '';
  try {
    const params = new URL(targetUrl, self.location.origin).searchParams;
    channel = params.get('c') || '';
    message = params.get('m') || '';
  } catch (_) {}

  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clients) => {
      for (const c of clients) {
        if ('focus' in c) {
          if (channel) {
            const msg = { type: 'navigate', channel };
            if (message) msg.message = message;
            c.postMessage(msg);
          } else {
            c.postMessage({ type: 'refresh' });
          }
          return c.focus();
        }
      }
      if (self.clients.openWindow) return self.clients.openWindow(targetUrl);
    })
  );
});

// 開いている画面でチャンネルが既読になったら、同じ tag の通知を閉じる。
self.addEventListener('message', (event) => {
  const data = event.data || {};
  if (data.type !== 'dismiss' || !data.channel) return;
  const tag = 'noticord-' + data.channel;
  event.waitUntil(
    self.registration.getNotifications({ tag }).then((notifications) => {
      for (const notification of notifications) notification.close();
    })
  );
});
