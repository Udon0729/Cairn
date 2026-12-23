// Keep drafts and PDFs off browser caches; requests always go to the private origin.
self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()))
self.addEventListener('fetch', (event) => {
  if (event.request.mode === 'navigate') event.respondWith(fetch(event.request))
})

self.addEventListener('push', (event) => {
  const data = event.data?.json() || {}
  const state = {
    completed: '実験が完了しました',
    unverified: '実験結果の確認が必要です',
    failed: '実験が失敗しました',
    cancelled: '実験が中止されました',
    git: 'Git の更新があります',
    gitError: 'Git の接続を確認してください',
    test: 'テスト通知です',
  }[data.state]
  const id = /^[a-f0-9-]{36}$/.test(data.event) ? data.event : ''
  event.waitUntil(
    self.registration.showNotification('Cairn', {
      body: state || '実験ノートが更新されました',
      icon: '/papers/icon.png',
      tag: 'papers-' + (id || 'test'),
      data: { id },
    }),
  )
})
self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const target = new URL('research.html', self.registration.scope)
  const id = event.notification.data?.id
  if (id) target.searchParams.set('event', id)
  event.waitUntil(self.clients.openWindow(target.href))
})
