import {
  latestSearch,
  initialData,
  navigation,
  figure,
  $,
  api as call,
  date,
  esc,
} from './source.js'

navigation('research')

const labels = {
  all: 'すべて',
  git: 'Git 更新あり',
  gitError: 'Git 確認失敗',
  running: '実行中',
  failed: '失敗',
  unverified: '未検証',
  analysis: '未分析',
  manuscript: '原稿未反映',
  planned: '計画中',
  completed: '完了',
  cancelled: '中止',
}
const icons = {
  running: 'activity',
  failed: 'circle-alert',
  unverified: 'scan-search',
  analysis: 'chart-no-axes-combined',
  manuscript: 'notebook-pen',
}
const tag = (state) => '<span class="tag ' + state + '">' + labels[state] + '</span>'
const detail = (row, rev) =>
  'experiments.html?' +
  new URLSearchParams({ study: row.study, run: row.run, ...(rev ? { revision: rev } : {}) })
const panel = $('#panel')
let start = 0,
  eventStart = 0,
  current,
  delay,
  projects = new Map(),
  last = ''
const api = (op, data) => call('/research', { op, ...data })
function error(e) {
  $(panel.open ? '#feedback' : '#notice').textContent = e.message
}
function modal(title, html) {
  $('#title').textContent = title
  $('#content').innerHTML = html
  $('#feedback').textContent = ''
  panel.showModal()
}
$('#close').onclick = () => panel.close()
function peerStatus(peers) {
  return Object.keys(peers)
    .map((h) => {
      const p = peers[h],
        online = p && Date.now() - p.time < 16000
      const label = !online
        ? '未接続'
        : p.blocked
          ? '競合 ' + p.blocked + ' 件'
          : p.pending
            ? '送信待ち ' + p.pending + ' 件'
            : '接続中'
      return (
        '<div>' +
        esc(h) +
        '<span class="' +
        (label === '接続中' ? '' : 'offline') +
        '">' +
        label +
        '</span></div>'
      )
    })
    .join('')
}
function pages(id, from, total, size, go) {
  const dest = $(id)
  dest.innerHTML =
    total > size
      ? '<button ' +
        (from === 0 ? 'disabled' : '') +
        '>前へ</button><span>' +
        (from + 1) +
        '–' +
        Math.min(total, from + size) +
        ' / ' +
        total +
        '</span><button ' +
        (from + size >= total ? 'disabled' : '') +
        '>次へ</button>'
      : ''
  dest.querySelectorAll('button').forEach(
    (b, i) =>
      (b.onclick = () => {
        go(from + (i ? size : -size))
        refresh().catch(error)
      }),
  )
}
function entry(r, i) {
  const done = r.state === 'completed'
  const project = r.project ? projects.get(r.project) || '関連原稿を確認' : '原稿未指定'
  const checks = done
    ? '<div class="entryfoot"><span class="tag ' +
      (r.analyzed ? 'checked' : '') +
      '">' +
      (r.analyzed ? '分析済み' : '未分析') +
      '</span><span class="tag ' +
      (r.included ? 'checked' : '') +
      '">' +
      (r.included ? '反映済み' : '原稿未反映') +
      '</span></div>'
    : ''
  return (
    '<div class="entry"><a class="runlink" href="' +
    esc(detail(r)) +
    '"><div class="runhead">' +
    tag(r.state) +
    '<strong>' +
    esc(r.variant) +
    '</strong></div><small>' +
    esc(r.study + ' / ' + r.run + ' · ' + r.host + ' · ' + date(r.updated)) +
    '</small>' +
    esc(r.question) +
    '<small>' +
    esc(project) +
    (r.target ? ' · ' + esc(r.target) : '') +
    '</small>' +
    checks +
    (r.next ? '<p>次の作業　' + esc(r.next) + '</p>' : '') +
    '</a><div class="score">' +
    (done
      ? '<b>' +
        esc(r.metric + ' ' + r.score + r.unit) +
        '</b><button data-review="' +
        i +
        '">確認</button>' +
        (r.affected
          ? '<a class="btn" href="projects.html?tab=evidence&project=' +
            esc(r.project) +
            '">主張 ' +
            r.affected +
            ' 件を再確認</a>'
          : '')
      : '<a class="btn" href="' + esc(detail(r)) + '">詳細</a>') +
    '</div></div>'
  )
}
function review(row) {
  const project = projects.get(row.project)
  modal(
    '結果の確認',
    '<p>' +
      esc(row.study + ' / ' + row.run + ' · ' + row.variant) +
      '</p><form id="review"><label class="reviewChoice"><input type="checkbox" name="analyzed" ' +
      (row.analyzed ? 'checked' : '') +
      '>分析済み</label><label class="reviewChoice"><input type="checkbox" name="included" ' +
      (row.included ? 'checked' : '') +
      (!project ? ' disabled' : '') +
      '>原稿に反映済み</label><p>' +
      esc(project || '実験ノートの設定で原稿を指定してください。') +
      '</p><p>この確認は手動の記録です。実験データや原稿は変更しません。</p><div class="actions"><button class="primary">保存</button><a class="btn" href="' +
      esc(detail(row)) +
      '">実行の詳細</a>' +
      (project
        ? '<a class="btn" href="./?detail=' +
          row.project +
          '">原稿を開く</a><a class="btn" href="projects.html?tab=evidence&project=' +
          row.project +
          '">主張・投稿版</a>'
        : '') +
      '</div></form>',
  )
  $('#review').onsubmit = async (e) => {
    e.preventDefault()
    const form = e.currentTarget,
      b = form.querySelector('button')
    b.disabled = true
    try {
      const { study, run, rev, project, version } = row
      await api('review', {
        study,
        run,
        rev,
        project,
        version,
        analyzed: form.elements.analyzed.checked,
        included: form.elements.included.checked,
      })
      if (form.isConnected) panel.close()
      await refresh()
    } catch (e) {
      error(e)
      b.disabled = false
    }
  }
}
function draw(result, view) {
  const { counts, rows, inbox, hosts, pageSize } = result
  const host = $('#host')
  const names = [...new Set([...hosts, ...(host.value ? [host.value] : [])])]
  if (JSON.stringify(names) !== host.dataset.names) {
    const prev = host.value
    host.dataset.names = JSON.stringify(names)
    host.replaceChildren(new Option('全ホスト', ''), ...names.map((h) => new Option(h, h)))
    host.value = prev
  }
  $('#cards').innerHTML = Object.entries(icons)
    .map(
      ([key, icon]) =>
        '<button data-view="' +
        key +
        '" class="' +
        (counts[key] && ['failed', 'unverified'].includes(key) ? 'alert' : '') +
        '" aria-pressed="' +
        (key === view) +
        '">' +
        (key === 'manuscript'
          ? '<span><span class="manuscriptLabel">原稿</span>未反映</span>'
          : labels[key]) +
        '<img alt="" src="icons/' +
        icon +
        '.svg"><strong>' +
        counts[key] +
        '</strong></button>',
    )
    .join('')
  $('#resultTitle').textContent = '実行一覧 · ' + counts[view] + ' 件'
  $('#results').innerHTML =
    rows.map(entry).join('') ||
    '<div class="empty">' +
      figure('research') +
      '<b>' +
      (counts.all ? 'この状態の実行はありません' : '該当する実行はありません') +
      '</b><span>実験ノートで計画を作成するか検索条件を変更してください。</span><a class="btn" href="experiments.html">実験ノートを開く</a></div>'
  pages('#pages', start, counts[view], pageSize, (n) => {
    start = n
    $('#cards').scrollIntoView()
  })
  $('#badge').textContent = inbox.unread ? inbox.unread : ''
  $('#unread').textContent = '未読 ' + inbox.unread + ' 件'
  $('#seen').disabled = !inbox.unread
  $('#inbox').innerHTML =
    inbox.notifications
      .map(
        (n) =>
          '<button data-event="' +
          n.id +
          '" class="message ' +
          (n.seen ? '' : 'unread') +
          '"><div>' +
          tag(n.state) +
          '<small>' +
          date(n.created) +
          '</small></div><b>' +
          (n.study === null ? '原稿の Git 連携を確認' : esc(n.run)) +
          '</b><small>' +
          (n.study === null ? '' : esc(n.study) + ' · v' + n.rev) +
          '</small></button>',
      )
      .join('') || '<div class="empty">実験の進捗と Git の更新をここに表示します。</div>'
  pages('#historyPages', eventStart, inbox.total, inbox.eventSize, (n) => {
    eventStart = n
    $('#unread').scrollIntoView()
  })
}
const search = latestSearch('/research')
async function refresh() {
  const view = $('#view').value
  const first = initialData('dashboard')
  const result =
    first && view === 'all' && !$('#q').value && !$('#project').value && !$('#host').value
      ? first
      : await search({
          op: 'dashboard',
          view,
          start,
          eventStart,
          project: $('#project').value,
          host: $('#host').value,
          q: $('#q').value,
        })
  if (!result) return
  if (start && result.counts[view] <= start) {
    start = 0
    return refresh()
  }
  current = result
  const { peers, ...rest } = result
  $('#peers').hidden = !Object.keys(peers).length
  $('#peers').innerHTML = peerStatus(peers)
  const key = JSON.stringify([view, rest, projects.size])
  if (last !== key) {
    draw(result, view)
    last = key
  }
  $('#notice').textContent = ''
}
function schedule(ms = 80) {
  clearTimeout(delay)
  delay = setTimeout(() => refresh().catch(error), ms)
}
async function follow(id, replace = false) {
  const item = await api('open', { id })
  const url =
    item.study === null
      ? 'git.html?project=' + encodeURIComponent(item.run)
      : detail(item, item.rev)
  if (replace) location.replace(url)
  else location.assign(url)
}
function showInbox(active) {
  $('.layout').classList.toggle('alerts', active)
  $('#showRuns').setAttribute('aria-pressed', String(!active))
  $('#showAlerts').setAttribute('aria-pressed', String(active))
}
$('#showRuns').onclick = () => showInbox(false)
$('#showAlerts').onclick = () => showInbox(true)
$('#seen').onclick = async () => {
  try {
    await api('seen', { through: current.inbox.through })
    await refresh()
  } catch (e) {
    error(e)
  }
}
$('#results').onclick = (e) => {
  const b = e.target.closest('[data-review]')
  if (b) review(current.rows[Number(b.dataset.review)])
}
$('#inbox').onclick = (e) => {
  const b = e.target.closest('[data-event]')
  if (b) follow(b.dataset.event).catch(error)
}
$('#view').replaceChildren(...Object.entries(labels).map(([key, label]) => new Option(label, key)))
$('#cards').onclick = (e) => {
  const b = e.target.closest('[data-view]')
  if (!b) return
  showInbox(false)
  $('#view').value = b.dataset.view === $('#view').value ? 'all' : b.dataset.view
  start = 0
  schedule(0)
}
for (const el of document.querySelectorAll('select,#q'))
  el.oninput = (e) => {
    if (e.isComposing) return
    start = 0
    clearTimeout(delay)
    refresh().catch(error)
  }
$('#q').oncompositionend = $('#q').oninput
async function pushSettings() {
  modal(
    'この端末の通知',
    '<p>iPhone・iPad では Safari の共有メニューから「ホーム画面に追加」し、追加したアプリで設定してください。</p><p>実験と Git 連携の通知には状態だけを表示します。ブラウザのプッシュ配信サービスを利用し、通知を開くには Tailscale 接続が必要です。</p><div id="pushActions" class="actions"></div>',
  )
  const area = $('#pushActions')
  if (!('serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window)) {
    area.textContent = 'この環境ではプッシュ通知を利用できません。通知履歴は引き続き使えます。'
    return
  }
  await navigator.serviceWorker.register('sw.js')
  const sw = await navigator.serviceWorker.ready
  let sub = await sw.pushManager.getSubscription()
  const status = await api('device', { endpoint: sub?.endpoint })
  if (!area.isConnected) return
  const show = (on) => {
    area.innerHTML = on
      ? '<button data-action="test" class="primary">テスト通知</button><button data-action="off">通知を解除</button>'
      : '<button data-action="on" class="primary">通知を有効にする</button>'
  }
  show(status.subscribed)
  area.onclick = async (e) => {
    const btn = e.target.closest('[data-action]')
    if (!btn) return
    const mode = btn.dataset.action
    area.querySelectorAll('button').forEach((b) => (b.disabled = true))
    try {
      if (mode === 'on') {
        if ((await Notification.requestPermission()) !== 'granted')
          throw Error('このアプリの通知を端末の設定で許可してください。')
        const key = Uint8Array.from(
          atob(status.publicKey.replace(/-/g, '+').replace(/_/g, '/') + '='),
          (c) => c.charCodeAt(0),
        )
        sub = await sw.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key })
        await api('subscribe', sub.toJSON())
        show(true)
      } else if (mode === 'off') {
        await api('unsubscribe', { endpoint: sub.endpoint })
        await sub.unsubscribe()
        sub = null
        show(false)
      } else await api('test', { endpoint: sub.endpoint })
      if (area.isConnected)
        $('#feedback').textContent =
          mode === 'test'
            ? '配信サービスが受け付けました。端末で受信を確認してください。'
            : mode === 'on'
              ? 'この端末の通知を有効にしました。'
              : 'この端末の通知を解除しました。'
    } catch (e) {
      if (area.isConnected) error(e)
    } finally {
      area.querySelectorAll('button').forEach((b) => (b.disabled = false))
    }
  }
}
$('#push').onclick = () => pushSettings().catch(error)
async function startPage() {
  const id = new URL(location.href).searchParams.get('event')
  if (id)
    try {
      await follow(id, true)
      return
    } catch (e) {
      error(e)
      history.replaceState({}, '', 'research.html')
    }
  const choices = initialData('choices')
  const ready = choices ? null : refresh().catch(error)
  const papers = choices ?? (await call('?choices').catch(() => []))
  projects = new Map(papers.map((p) => [p.id, p.name]))
  for (const [id, name] of projects) $('#project').add(new Option(name, id))
  if (choices) return refresh()
  if (current && projects.size) draw(current, $('#view').value)
  await ready
}
startPage().catch(error)
const feed = new EventSource('api/experiment-feed')
feed.onmessage = () => {
  if (!document.hidden) schedule()
}
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) schedule()
})
setInterval(() => {
  if (!document.hidden) schedule()
}, 15000)
