import { label, describe } from './criteria.js'
import {
  initialData,
  navigation,
  $,
  api,
  calendarDay,
  dueField,
  date,
  esc,
  icon,
  pdfTask,
} from './source.js'

navigation('index')

const dialog = $('#panel')
const phases = ['執筆中', 'レビュー中', '投稿済み', '採択済み', '保管']
const day = () => new Date().toLocaleDateString('sv-SE')
const days = (v) => Math.round((Date.parse(v) - Date.parse(day())) / 86400000)
const remain = (v) =>
  days(v) < 0 ? '期限超過' : days(v) === 0 ? '今日' : 'あと ' + days(v) + ' 日'
const hasDeadline = (p) => p.due && phases.indexOf(p.phase) < 2
const deadline = (p) => esc(calendarDay(p.due)) + ' · ' + remain(p.due)
const editor = (p) => '/project/' + p.id
const pdf = (p) => 'api/' + p.id + '/latest.pdf'
const stale = (p) =>
  p.build && (p.build.date < p.lastUpdated || p.backups[0]?.hash !== p.build.hash)
const status = (p) =>
  p.busy
    ? '処理中'
    : !p.build
      ? '未生成'
      : stale(p)
        ? '更新あり'
        : p.build.ok
          ? 'PDF · ' + (p.build.pages ? p.build.pages + 'ページ' : '生成済み')
          : '生成エラー'
const edit = (p) => `<a href="${editor(p)}" class="btn">${icon('pencil-line')}編集</a>`
const pdfLabel = (p) => (p.build.ok && !stale(p) ? 'PDF' : '前回のPDF')
const pdfLink = (p) =>
  p.build?.pdfAt
    ? `<a class="btn pdf" href="${pdf(p)}" target="_blank" rel="noopener">${icon('file-text')}${pdfLabel(p)}</a>`
    : ''
let items = [],
  filter = 'all',
  timer
function message(text) {
  const box = dialog.open ? $('#message') : $('#toast')
  box.textContent = text
  box.hidden = false
  if (box.id === 'toast') {
    clearTimeout(timer)
    timer = setTimeout(() => (box.hidden = true), 4500)
  } else dialog.scrollTop = 0
}
function saveSettings({ id, revision, phase, due, tags, note, star, cloud, agent }, changes) {
  return api('/' + id + '/meta', {
    revision,
    phase,
    due,
    tags,
    note,
    star,
    cloud,
    agent,
    ...changes,
  })
}
async function load(fresh = false) {
  try {
    items = fresh ? await api('?refresh') : (initialData('papers') ?? (await api()))
    $('#status').textContent = '接続済み'
    $('#status').className = 'good'
    render()
  } catch (e) {
    $('#status').textContent = '未接続'
    $('#status').className = 'error'
    if (!items.length)
      $('#list').textContent = '原稿を取得できません。接続を確認して更新してください。'
    throw e
  }
}
function render() {
  if ($('#today')) {
    $('#today').dateTime = day()
    const weekday = new Date().toLocaleDateString('en-US', { weekday: 'short' })
    $('#today').textContent = calendarDay(day()) + '  ' + weekday.toUpperCase()
  }
  const upcoming = items.filter(hasDeadline).sort((a, b) => a.due.localeCompare(b.due))
  const pending = items.filter((p) => p.proposal)
  const side = (a, title, ic, sub, empty) =>
    `<section><h3>${icon(ic)}${title}</h3>${a.map((p) => `<button class="sideLink" data-id="${p.id}" data-act="detail"><span>${esc(p.name)}</span><span class="muted small">${sub(p)}</span></button>`).join('') || '<p>' + empty + '</p>'}</section>`
  $('#side').innerHTML =
    (pending.length ? side(pending, '修正案', 'sparkles', () => '確認する', '') : '') +
    side(
      upcoming,
      '投稿締切',
      'calendar-days',
      deadline,
      '締切の予定はありません。<br>原稿の設定から登録できます。',
    ) +
    side(
      items
        .filter((p) => p.backups.length)
        .sort((a, b) => b.backups[0].date.localeCompare(a.backups[0].date))
        .slice(0, 4),
      '最近のバックアップ',
      'history',
      (p) => date(p.backups[0].date),
      '原稿の変更を30分ごとに確認します。',
    )
  visible.disconnect()
  list.innerHTML = items.map(manuscript).join('')
  for (const link of list.querySelectorAll('a.cover')) visible.observe(link)
  rows()
}

const compact = $('#compact')
const list = $('#list')
const thumbs = new Map()
const manuscriptText = new WeakMap()
const visible = new IntersectionObserver((entries) => {
  for (const { target, isIntersecting } of entries) {
    if (!isIntersecting) continue
    visible.unobserve(target)
    const key = target.dataset.version
    if (!thumbs.has(key)) thumbs.set(key, thumbnail(target.href))
    thumbs.get(key).then((canvas) => {
      if (canvas && target.isConnected) target.replaceChildren(canvas)
    })
  }
})
async function thumbnail(url) {
  try {
    const cover = new Image()
    cover.src = new URL('cover.png', url)
    await cover.decode()
    const canvas = document.createElement('canvas')
    canvas.width = cover.naturalWidth
    canvas.height = cover.naturalHeight
    canvas.getContext('2d').drawImage(cover, 0, 0)
    return canvas
  } catch {
    // Offline renderer unavailable. Let PDF.js try the original document.
  }
  let task
  try {
    task = await pdfTask(url, { disableStream: true, disableAutoFetch: true })
    const doc = await task.promise
    const page = await doc.getPage(1)
    const { width, height } = page.getViewport({ scale: 1 })
    const viewport = page.getViewport({ scale: Math.min(270 / width, 400 / height) })
    const canvas = document.createElement('canvas')
    canvas.width = viewport.width
    canvas.height = viewport.height
    await page.render({ canvasContext: canvas.getContext('2d'), viewport }).promise
    return canvas
  } catch {
    // Keep the PDF link usable when its first page cannot be rendered.
  } finally {
    if (task) await task.destroy()
  }
}
function density(value) {
  compact.setAttribute('aria-pressed', value)
  list.classList.toggle('compact', value)
}
// Only animate explicit layout changes. Search and background refreshes stay immediate.
function revealList() {
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return
  list.animate([{ translate: '0 5px' }, { translate: '0 0' }], {
    duration: 180,
    easing: 'ease-out',
  })
}
try {
  const saved = localStorage.getItem('papers.compact')
  density(saved === null ? !!navigator.connection?.saveData : saved === 'true')
} catch {
  density(!!navigator.connection?.saveData)
}
compact.onclick = () => {
  density(!list.classList.contains('compact'))
  revealList()
  try {
    localStorage.setItem('papers.compact', list.classList.contains('compact'))
  } catch {
    // Private browsing can disable storage.
  }
}
function cover(p) {
  if (!p.build?.pdfAt) return `<div class="cover" aria-hidden="true">${icon('file-text')}</div>`
  return `<a href="${pdf(p)}" target="_blank" rel="noopener" class="cover" data-version="${p.id}-${esc(p.build.pdfAt)}" aria-label="${esc(p.name)} の${pdfLabel(p)}を開く">${icon('file-text')}</a>`
}
function manuscript(p) {
  return `<article data-id="${p.id}" class="row" aria-label="${esc(p.name)}">
    ${cover(p)}
    <div class="info">
      <span class="tag t${phases.indexOf(p.phase)}">${p.phase}</span>${esc(p.tags)}
      ${hasDeadline(p) ? `<span class="${days(p.due) <= 3 ? 'error' : ''}">締切 ${deadline(p)}</span>` : ''}
      ${p.proposal ? '<b>修正案あり</b>' : ''}
    </div>
    <div class="rowTools">
      <button data-act="star" class="icon ${p.star ? 'starred' : ''}" aria-pressed="${p.star}" aria-label="お気に入り切替">${icon('star')}</button>
      <button class="icon" data-act="detail" aria-label="詳細と設定">${icon('ellipsis')}</button>
    </div>
    <div class="text">
      <button class="title" data-act="detail">${esc(p.name)}</button>
      <div class="info">
        <span>${date(p.lastUpdated)} 更新</span>
        <span class="${p.build && !p.build.ok ? 'error' : ''}">${status(p)}</span>
        ${p.build?.todos ? '<span>TODO ' + p.build.todos + '</span>' : ''}
      </div>
      ${p.note ? '<p class="memo">' + esc(p.note) + '</p>' : ''}
    </div>
    <div class="actions">${pdfLink(p)}${edit(p)}</div>
    <div class="shortcuts">${paperLinks(p)}</div>
  </article>`
}
function rows() {
  const query = $('#search').value.toLowerCase().trim()
  let count = 0
  for (const [i, p] of items.entries()) {
    if (!manuscriptText.has(p))
      manuscriptText.set(p, [p.name, p.tags, p.note, p.phase].join(' ').toLowerCase())
    const show =
      (filter === 'archive'
        ? p.phase === '保管'
        : p.phase !== '保管' && (filter !== 'stars' || p.star)) &&
      manuscriptText.get(p).includes(query)
    if (show) count++
    const row = list.children[i]
    if (row.hidden === show) row.hidden = !show
  }
  $('#total').textContent = '原稿 ' + count + ' 件'
  for (const b of document.querySelectorAll('.tabs button'))
    b.setAttribute('aria-pressed', b.dataset.act === filter)
  const empty = query
    ? '検索条件に一致する原稿はありません'
    : {
        all: '原稿は未登録です。「新規原稿」から作成できます。',
        stars: 'お気に入りの原稿はありません',
        archive: '保管中の原稿はありません',
      }[filter]
  list.querySelector('.blank')?.remove()
  if (!count) list.insertAdjacentHTML('beforeend', '<p class="blank">' + empty + '</p>')
}
function panel(title, body, id = '') {
  dialog.dataset.id = id
  dialog.innerHTML =
    `<div class="heading2"><h2 id="panelTitle">${esc(title)}</h2><button class="icon" data-act="close" aria-label="閉じる">${icon('x')}</button></div><div id="message" role="status"></div>` +
    body
  if (!dialog.open) dialog.showModal()
  dialog.scrollTop = 0
}
function newPaper() {
  panel(
    '新規原稿',
    `<form id="create"><label>原稿名<input required name="name" maxlength="100" placeholder="例　音声認識の研究ノート" autofocus></label>
  <label>テンプレート<select name="kind"><option value="ja">日本語 · LuaLaTeX</option><option value="en">English · pdfLaTeX</option><option value="zip">ZIP をインポート</option></select></label>
  <div hidden id="file"><label>原稿 ZIP（32 MiB まで）<input type="file" accept=".zip" name="zip"></label><small>信頼できる原稿だけを取り込んでください。必要に応じてエディタでコンパイラを設定してください。</small></div>
  <button class="primary">作成してエディタを開く</button></form>`,
  )
  $('select').onchange = (e) => {
    $('#file').hidden = e.target.value !== 'zip'
    $('input[type=file]').required = !$('#file').hidden
  }
}
function buildMessages(b) {
  const labels = { error: 'エラー', review: '要確認', minor: '軽微', info: '情報' }
  const items =
    b.diagnostics || b.warnings.map((message) => ({ level: 'review', message, count: 1 }))
  return Object.entries(labels)
    .map(([level, label]) => {
      const group = items.filter((item) => item.level === level)
      if (!group.length) return ''
      const total = group.reduce((n, item) => n + item.count, 0)
      const lines = group
        .map(
          (item) => '<p>' + esc(item.message) + (item.count > 1 ? ' × ' + item.count : '') + '</p>',
        )
        .join('')
      return (
        '<details class="diag ' +
        level +
        '" ' +
        (level === 'error' ? 'open' : '') +
        '><summary>' +
        label +
        ' · ' +
        total +
        ' 件</summary>' +
        lines +
        '</details>'
      )
    })
    .join('')
}
function paperLinks(p) {
  return `<a class="versions" href="references.html?project=${p.id}">参考文献</a>
    <a class="versions" href="explore.html?source=paper:${p.id}">研究探索</a>
    <a class="versions" href="experiments.html?project=${p.id}">実験ノート</a>
    <a class="versions" href="projects.html?tab=evidence&project=${p.id}">主張・投稿版</a>
    ${
      p.build?.pdfAt
        ? `<a class="versions" href="versions.html?project=${p.id}">PDF 履歴・比較</a>
    <a class="versions" href="sync.html?project=${p.id}">SyncTeX</a>`
        : ''
    }`
}
function detail(p) {
  const b = p.build
  panel(
    p.name,
    `<div class="muted small">${date(p.lastUpdated)} 更新 · ローカル原稿</div>
  <div class="paperSwitch" role="group" aria-label="原稿の詳細">
    <button aria-pressed="true" aria-controls="paperActions">原稿の操作</button>
    <button aria-pressed="false" aria-controls="settings">原稿設定</button>
  </div>
  <div class="manuscript">
  <section id="paperActions" aria-label="原稿の操作">
  <div class="actions">${edit(p)}${pdfLink(p)}<button class="primary" data-act="compile">PDF を生成</button></div>
  ${
    b
      ? `<div class="box"><b class="${b.ok ? 'ok' : 'error'}">${status(p)}</b> · ${date(b.date)}　TeX ${b.chars} 文字 · <span class="todo">TODO ${b.todos}</span>
  ${buildMessages(b)}</div>`
      : ''
  }
  <h3>執筆・資料</h3>
  <div class="paperTools">${paperLinks(p)}
  <a href="git.html?project=${p.id}" class="versions">${p.gitLinked ? 'Git 連携済み · 比較' : 'Git 双方向同期'}</a>
  ${p.proposal ? '<button data-act="review">修正案を確認</button>' : ''}
  </div>
  <h3>投稿・査読</h3>
  <div class="paperTools">
  <button data-act="results">数値を照合</button>
  <button data-act="report">投稿前チェック</button>
  <a class="versions" href="projects.html?tab=submit&project=${p.id}">投稿用 ZIP</a>
  <a class="versions" href="projects.html?tab=reviews&project=${p.id}">査読対応</a>
  </div>
  <div class="line"><h3>バックアップ（${p.backups.length}）</h3><button data-act="snapshot">${icon('save')}今すぐ保存</button></div>
  <details><summary>ZIP の取得・別原稿に復元</summary><small>30分ごとに変更を確認。本文と添付ファイルをこのマシンに保存します。</small>
  ${p.backups.map((b) => `<div class="item"><span>${date(b.date)} · ${Math.ceil(b.size / 1024)} KB</span><div class="actions"><a href="api/${p.id}/${b.key}.zip" download="${esc(p.name)}.zip">${icon('download')}ZIP</a><button data-key="${b.key}" data-act="restore">コピーを復元</button></div></div>`).join('')}</details>
  </section>
  <form id="settings"><h3>原稿設定</h3>
  <div class="pair"><label>進捗<select name="phase">${phases.map((s) => '<option' + (p.phase === s ? ' selected' : '') + '>' + s + '</option>').join('')}</select></label>${dueField(p.due, '投稿締切')}</div>
  <label>タグ<input name="tags" maxlength="150" placeholder="学会名・テーマ" value="${esc(p.tags)}"></label>
  <label>メモ<textarea name="note" rows="3" maxlength="4000" placeholder="次に取り組むこと">${esc(p.note)}</textarea></label>
  <label>Overleaf Cloud のプロジェクトURL<input name="cloud" ${p.gitLinked ? 'readonly' : ''} type="url" placeholder="https://www.overleaf.com/project/…" value="${esc(p.cloud)}"></label>
  <div class="actions"><button type="button" data-act="cloud-check">Git 接続を確認</button>
  ${p.cloud ? '<a href="' + esc(p.cloud) + '" target="_blank" rel="noreferrer">Overleaf Cloud で開く ↗</a>' : ''}</div>
  <small id="cloudStatus" role="status">個人用トークンで読み取り権限を確認します。保存・同期・書き込みは行いません。</small>
  <label class="check"><input type="checkbox" name="agent" ${p.agent ? 'checked' : ''}>ローカル MCP での原稿・メモの取得と修正提案を許可</label>
  <small>接続した AI クライアントに原稿が渡ります。修正は承認後に別原稿として保存します。</small>
  <button class="primary">設定を保存</button></form></div>`,
    p.id,
  )
  const buttons = dialog.querySelectorAll('.paperSwitch button')
  for (const button of buttons) {
    button.onclick = () => {
      for (const tab of buttons) tab.setAttribute('aria-pressed', tab === button)
    }
  }
}
async function openReport(p, report = null, choice = null) {
  const [profiles, history, saved] = await Promise.all([
    api('/profiles'),
    api('/' + p.id + '/reports'),
    report || api('/' + p.id + '/preflight'),
  ])
  if (dialog.open && dialog.dataset.id === p.id) reportPanel(p, saved, profiles, history, choice)
}
function resultLinks(group) {
  return (group.links || [])
    .map(
      (x) =>
        '<a class="sourceRun" href="experiments.html?study=' +
        encodeURIComponent(x.study) +
        '&run=' +
        encodeURIComponent(x.run) +
        '&revision=' +
        Number(x.revision) +
        '">' +
        esc(x.study + ' / ' + x.run + ' · v' + x.revision + ' · ' + x.metric + ' ' + x.score) +
        ' ↗</a>',
    )
    .join('')
}
function reportPanel(p, report, profiles, history, choice) {
  const policy = report.policy || {}
  const groups = report.groups || []
  const profile = report.profile
  const active = profiles.filter((v) => !v.archived)
  const updated = profile && !active.some((v) => v.id === profile.id && v.rev === profile.rev)
  const stale =
    report.date &&
    (report.date < p.lastUpdated ||
      report.hash !== p.backups[0]?.hash ||
      report.date !== p.build?.date)
  const badges = {
    ok: '適合',
    warn: '要確認',
    error: '不適合',
    skip: '対象外',
    unknown: '未確認',
    manual: '目視確認',
  }
  const general = { ...badges, ok: '確認済', error: '要修正' }
  const rows = groups
    .map((g) => {
      const heading =
        '<span class="badge ' +
        g.state +
        '">' +
        general[g.state] +
        '</span><b>' +
        esc(g.title) +
        '</b><span class="resultSummary">' +
        esc(g.summary) +
        '</span>'
      return g.details.length
        ? '<details class="result" open><summary>' +
            heading +
            '</summary><ul>' +
            g.details.map((s) => '<li>' + esc(s) + '</li>').join('') +
            (g.hidden ? '<li>ほか ' + g.hidden + ' 件</li>' : '') +
            '</ul>' +
            resultLinks(g) +
            '</details>'
        : '<div class="result">' + heading + '</div>'
    })
    .join('')
  const entry = (v) => v.id + '@' + v.rev
  const rules = profile?.rules
    .map((r, i) => {
      const g = report.compliance[i]
      const proof = r.url
        ? '<a target="_blank" rel="noopener noreferrer" href="' +
          esc(r.url) +
          '">' +
          esc(r.url) +
          ' ↗</a>'
        : '公式 URL 未登録'
      return (
        '<details class="result evidence"><summary><span class="badge ' +
        g.state +
        '">' +
        badges[g.state] +
        '</span><b>' +
        esc(describe(r)) +
        '</b><span class="resultSummary">' +
        esc(g.summary) +
        '</span></summary><div>' +
        proof +
        '<p>' +
        esc(r.section) +
        '</p><blockquote>' +
        esc(r.quote) +
        '</blockquote><p>' +
        esc(r.note) +
        '</p><small>' +
        (r.confirmedAt
          ? '根拠確認　' +
            esc(date(r.confirmedAt, true)) +
            ' · ' +
            esc(r.confirmedBy)
          : '未確認') +
        '</small></div></details>'
      )
    })
    .join('')
  const link = 'profiles.html?project=' + p.id
  panel(
    '投稿前チェック',
    `
 <div class="line"><b>${esc(p.name)} </b><button data-act="detail" class="subtle">原稿に戻る</button></div>
 <form id="preflight">
 <div class="line"><b>検査条件</b><a class="btn" href="${link}">投稿規定を管理 ↗</a></div>
 <label>投稿規定プロファイル<select name="profile" required></select></label>
 <div id="scopeInfo" class="small muted"></div>
 <div id="adHoc">
 <label>ページ上限（任意）<input type="number" name="pageLimit" min="1" max="9999" placeholder="例　6" value="${profile ? '' : (policy.pageLimit ?? '')}"></label>
 <small>個人設定で PDF 全体を確認します。投稿先の規定判定は行いません。</small>
 <label class="check"><input type="checkbox" name="anonymous" ${!profile && policy.anonymous ? 'checked' : ''}>匿名投稿のチェックを行う</label>
 </div>
 <div id="terms" hidden>
 <label>PDF 内で探す氏名・所属など（任意）<textarea name="terms" rows="2" maxlength="500" placeholder="改行またはカンマで区切って入力">${esc(policy.terms || '')}</textarea></label>
 <small>語句は検査記録に保存されます。MCP には渡しません。</small></div>
 <button class="primary">${icon('clipboard-check')}PDF を生成してチェック</button>
 <small>成功時は PDF 履歴に保存します。ソース検査は未使用の .tex ファイルも含みます。</small>
 </form>
 <section id="reportLog"></section>`,
    p.id,
  )
  const form = $('#preflight'),
    picker = form.elements.profile
  picker.add(new Option('個人設定・一般チェックのみ', 'personal'))
  for (const item of active) picker.add(new Option(label(item), entry(item)))
  const requested = choice || profile
  if (requested) {
    picker.value = entry(requested)
    if (!picker.value) {
      picker.add(new Option('規定が更新されました。版を選択してください', ''), 0)
      picker.value = ''
    }
  }
  function syncForm() {
    const selected = active.find((v) => entry(v) === picker.value)
    const personal = picker.value === 'personal'
    $('#adHoc').hidden = !personal
    form.elements.pageLimit.disabled = !personal
    form.elements.anonymous.disabled = !personal
    $('#scopeInfo').textContent = selected
      ? label(selected) +
        '　' +
        selected.rules.filter((r) => r.confirmedAt).length +
        ' / ' +
        selected.rules.length +
        ' 条件の根拠を確認済み。未確認の条件は判定に使用しません。'
      : ''
    $('#terms').hidden = personal
      ? !form.elements.anonymous.checked
      : !selected?.rules.some(
          (r) => r.kind === 'anonymous' && r.value === 'required' && r.confirmedAt,
        )
  }
  picker.onchange = syncForm
  form.elements.anonymous.onchange = syncForm
  syncForm()
  if (!groups.length) return
  const log = $('#reportLog')
  log.innerHTML =
    '<h3>検査記録</h3><div id="previous"></div><div class="actions"><b>' +
    esc(profile ? label(profile) : '個人設定・一般チェック') +
    '</b><span class="muted small">' +
    esc(date(report.date, true)) +
    '</span>' +
    (report.version
      ? '<a class="btn" href="api/' +
        p.id +
        '/' +
        report.version +
        '.pdf" target="_blank" rel="noopener">検査した PDF ↗</a>'
      : '') +
    '</div>' +
    (stale || updated
      ? '<p class="box error">過去の検査記録です。' +
        (updated ? '規定が更新または保管されています。' : '') +
        (stale ? '原稿または PDF が更新されています。' : '') +
        '再チェックしてください。</p>'
      : '') +
    (profile
      ? '<h3>投稿規定との照合</h3><p class="muted small">登録した各条件の判定です。項目を開くと根拠を確認できます。未登録の条件は検査していません。</p><section class="results">' +
        rules +
        '</section>'
      : '') +
    '<h3>一般チェック</h3><section class="results">' +
    rows +
    '</section>' +
    (policy.anonymous
      ? '<p class="muted small">氏名・所属、図中の文字、謝辞、自著の引用、共有リンクも目視で確認してください。</p>'
      : '')
  if (history.length > 1) {
    const menu = document.createElement('select')
    menu.setAttribute('aria-label', '検査記録を選択')
    for (const item of history) {
      const v = profiles.find((o) => o.id === item.profile)
      menu.add(
        new Option(
          date(item.date, true) +
            ' · ' +
            (v ? label({ ...v, rev: item.rev }) : '個人設定'),
          item.key,
        ),
      )
    }
    menu.value = report.key
    menu.onchange = () =>
      run(menu, async () => {
        const previous = await api('/' + p.id + '/report-' + menu.value)
        if (menu.isConnected) {
          // Browsing old reports must not change the next check's selected rules or personal settings.
          const keep = form
          reportPanel(p, previous, profiles, history, choice)
          $('#preflight').replaceWith(keep)
          $('#reportLog').scrollIntoView()
        }
      })
    $('#previous').append(menu)
  }
}

async function review(id, expectedKey) {
  const r = await api('/' + id + '/proposal')
  if (expectedKey && expectedKey !== r.key)
    throw Error('別の修正案に切り替わっています。原稿の詳細から開き直してください')
  const opts = r.options
  const choices = (values, selected) =>
    values.map((v) => `<option ${v === selected ? 'selected' : ''}>${esc(v)}</option>`).join('')
  panel(
    '修正案',
    `
  <p>${esc(r.summary)}</p>
  <pre class="patch">${r.diff
    .split('\n')
    .map(
      (l) =>
        '<span class="' +
        (l.startsWith('+') ? 'plus' : l.startsWith('-') ? 'minus' : '') +
        '">' +
        esc(l) +
        '</span>',
    )
    .join('\n')}</pre>
  <section class="box preview">
  <h3>${icon('git-compare')}承認前の PDF 比較</h3>
  ${
    opts?.mains.length
      ? `
    <div class="pair">
      <label>メインファイル<select id="previewMain">${choices(opts.mains, r.preview?.main || opts.main)}</select></label>
      <label>コンパイラ<select id="previewCompiler">${choices(['lualatex', 'pdflatex', 'xelatex', 'platex'], r.preview?.compiler || opts.compiler)}</select></label>
    </div>
    <button class="primary" data-act="preview" data-key="${r.key}">原稿と修正案を比較</button>
    <p class="muted">一時環境で両方を生成します。原稿と PDF 履歴は変わりません。独自の latexmk 設定は使いません。</p>
    `
      : 'プレビューできるメインファイルがありません。'
  }
  </section>
  <div class="actions"><button data-act="dismiss" data-key="${r.key}">却下</button><button class="primary" data-act="accept" data-key="${r.key}">承認して複製</button></div>
  `,
    id,
  )
}

async function run(btn, fn) {
  if (btn.disabled) return
  btn.disabled = true
  try {
    await fn()
  } catch (e) {
    message(e.message)
  } finally {
    btn.disabled = false
  }
}
document.addEventListener('submit', (e) => {
  e.preventDefault()
  const form = e.target,
    data = Object.fromEntries(new FormData(form))
  run(e.submitter || form.querySelector('.primary'), async () => {
    if (form.id === 'preflight') {
      const id = dialog.dataset.id
      message('PDF を生成し、原稿とログを検査しています…')
      const [profileId, rev] = data.profile.split('@')
      const payload =
        profileId === 'personal'
          ? {
              pageLimit: data.pageLimit ? Number(data.pageLimit) : null,
              anonymous: !!data.anonymous,
              terms: data.terms,
            }
          : { profile: { id: profileId, rev: Number(rev) }, terms: data.terms }
      const report = await api('/' + id + '/preflight', payload)
      await load()
      if (dialog.open && form.isConnected) {
        await openReport(
          items.find((p) => p.id === id),
          report,
        )
        $('#reportLog')?.scrollIntoView()
      }
    } else if (form.id === 'create') {
      const r = await api(
        '/new?' + new URLSearchParams({ name: data.name, kind: data.kind }),
        data.kind === 'zip' ? data.zip : {},
      )
      location.href = '/project/' + r.id
    } else {
      const id = dialog.dataset.id
      await saveSettings(
        items.find((p) => p.id === id),
        { ...data, agent: !!data.agent },
      )
      dialog.close()
      await load()
      message('設定を保存しました')
    }
  })
})
document.addEventListener('click', (e) => {
  if (e.target.closest('a.versions') && $('#settings')?.dataset.dirty === '1') {
    e.preventDefault()
    return message('先に設定を保存してください')
  }
  const btn = e.target.closest('[data-act]')
  if (!btn) return
  const act = btn.dataset.act,
    id = btn.closest('[data-id]')?.dataset.id,
    p = items.find((p) => p.id === id)
  run(btn, async () => {
    if (['stars', 'all', 'archive'].includes(act)) {
      if (filter === act) return
      filter = act
      rows()
      return revealList()
    }
    if (act === 'close') return dialog.close()
    if (act === 'refresh') {
      thumbs.clear()
      return load(true)
    }
    if (act === 'new') return newPaper()
    if (act === 'detail') return detail(p)
    if (act === 'star') {
      await saveSettings(p, { star: !p.star })
      return load()
    }
    if (act === 'cloud-check') {
      const input = $('#settings').elements.cloud
      const cloud = input.value.trim()
      const output = $('#cloudStatus')
      if (!cloud) {
        input.focus()
        output.textContent = 'Overleaf Cloud のプロジェクトURLを入力してください。'
        return
      }
      output.textContent = 'Overleaf Cloud の Git に接続しています…'
      input.oninput = () => {
        output.textContent = 'URL を変更した場合は再確認してください。'
      }
      try {
        const r = await api('/' + id + '/cloud-check', { cloud })
        if (input.value.trim() === cloud)
          output.textContent =
            '読み取り確認済み · ' + r.branch + ' · ' + r.tip.slice(0, 12) + '（同期なし）'
      } catch (e) {
        if (input.value.trim() === cloud) output.textContent = e.message
      }
      return
    }
    if ($('#settings')?.dataset.dirty === '1') throw Error('先に設定を保存してください')
    if (act === 'results') {
      const g = await api('/' + id + '/result-audit', {})
      if (dialog.open && dialog.dataset.id === id)
        panel(
          '実験結果の数値',
          '<div class="actions"><button data-act="detail">原稿に戻る</button></div><p class="box">' +
            esc(g.summary) +
            '</p><ul>' +
            g.details.map((line) => '<li>' + esc(line) + '</li>').join('') +
            '</ul>' +
            (g.hidden ? '<p>ほか ' + g.hidden + ' 件</p>' : '') +
            resultLinks(g),
          id,
        )
      return
    }
    if (act === 'report') {
      await openReport(p)
      return
    }
    if (act === 'review') return review(id)
    if (act === 'preview') {
      const key = btn.dataset.key
      const controls = dialog.querySelectorAll('select, [data-act=accept], [data-act=dismiss]')
      controls.forEach((c) => (c.disabled = true))
      message('原稿と修正案の PDF を生成中です…')
      try {
        const result = await api('/' + id + '/preview', {
          key,
          main: $('#previewMain').value,
          compiler: $('#previewCompiler').value,
        })
        if (dialog.open && btn.isConnected)
          location.href = 'versions.html?project=' + id + '&preview=' + result.key
      } finally {
        controls.forEach((c) => (c.disabled = false))
      }
      return
    }
    message(act === 'compile' ? 'コンパイル中…' : '処理中…')
    const r = await api('/' + id + '/' + act, { key: btn.dataset.key })
    if (r.id) {
      location.href = '/project/' + r.id
      return
    }
    await load()
    if (dialog.open && dialog.dataset.id === id) {
      detail(items.find((p) => p.id === id))
      message(
        act === 'snapshot'
          ? 'バックアップを確認しました'
          : act === 'dismiss'
            ? '却下しました'
            : r.ok
              ? 'PDF を生成しました'
              : '生成できませんでした',
      )
    }
  })
})
dialog.addEventListener('input', () => {
  if ($('#settings')) $('#settings').dataset.dirty = '1'
})
$('#search').oninput = rows
async function start(fresh) {
  try {
    await load(fresh)
    const params = new URLSearchParams(location.search)
    const id = params.get('detail')
    const project = items.find((p) => p.id === id)
    if (project) {
      const proposalKey = params.get('review')
      history.replaceState(null, '', './')
      detail(project)
      if (proposalKey && project.proposal) await review(id, proposalKey)
      else if (params.has('preflight'))
        await openReport(
          project,
          null,
          params.has('profile')
            ? { id: params.get('profile'), rev: Number(params.get('rev')) }
            : null,
        )
    }
  } catch (e) {
    message(e.message)
  }
}
start(false)
window.addEventListener('pageshow', (e) => {
  if (e.persisted) start(true)
})
if ('serviceWorker' in navigator) navigator.serviceWorker.register('sw.js')
