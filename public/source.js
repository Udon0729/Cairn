export const $ = (s) => document.querySelector(s)
export const params = new URLSearchParams(location.search)
export const id = params.get('project')
export const base = 'api/' + id + '/'
export const esc = (v) =>
  String(v ?? '').replace(
    /[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c],
  )
export const icon = (n) => '<img src="icons/' + n + '.svg" alt="">'
// A calendar deadline has no time zone. Only timestamps use the device's local time.
export const calendarDay = (value) =>
  String(value ?? '').replace(/^(\d{4})-(\d{2})-(\d{2})$/, '$1/$2/$3')
const stamp = {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
}
const minutes = new Intl.DateTimeFormat('ja-JP', stamp)
const seconds = new Intl.DateTimeFormat('ja-JP', { ...stamp, second: '2-digit' })
export function date(value, precise = false) {
  if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return calendarDay(value)
  const time = new Date(value)
  return (!value && value !== 0) || Number.isNaN(time.getTime())
    ? '—'
    : (precise ? seconds : minutes).format(time)
}

// Native date controls ignore the page language on some systems. Use their
// calendar and ISO form value alongside a locale-independent editable date.
export function dueField(value, label, task = false) {
  const control = `<span class="dateField">
    <input type="text" inputmode="numeric" autocomplete="off" maxlength="10" placeholder="yyyy/mm/dd" aria-label="${esc(label)}" value="${esc(calendarDay(value))}">
    ${icon('calendar-days')}
    <input type="date" ${task ? '' : 'name="due"'} aria-label="${esc(label)}のカレンダー" value="${esc(value)}">
  </span>`
  return task ? control : `<div class="dateLabel">${esc(label)}${control}</div>`
}

document.addEventListener('input', ({ target }) => {
  if (!target.matches('.dateField input')) return
  const [text, picker] = target.parentElement.querySelectorAll('input')
  if (target === picker) text.value = calendarDay(picker.value)
  else {
    const digits = text.value.normalize('NFKC').replace(/^(\d{4})(\d{2})(\d{2})$/, '$1/$2/$3')
    const day = digits.replaceAll('/', '-')
    picker.value = /^\d{4}-\d{2}-\d{2}$/.test(day) ? day : ''
    if (picker.value) text.value = calendarDay(picker.value)
  }
  text.setCustomValidity(
    text.value && !picker.value ? '実在する日付を yyyy/mm/dd 形式で入力してください。' : '',
  )
})

// The HTML contains one private snapshot. Subsequent refreshes always use the API.
const seed = $('#first-view')
const firstView = seed ? JSON.parse(seed.textContent) : {}
seed?.remove()
export function initialData(key) {
  const value = firstView[key]
  delete firstView[key]
  return value
}

const root = document.documentElement
function restoreAppearance() {
  try {
    root.classList.toggle('night', localStorage.getItem('cairn.theme') === 'dark')
  } catch {
    // The theme can still change for this page with storage disabled.
  }
  const night = root.classList.contains('night')
  $('meta[name=theme-color]')?.setAttribute('content', night ? '#171a29' : '#fae6e3')
  $('.theme')?.setAttribute('aria-pressed', night)
}
restoreAppearance()
window.addEventListener('pageshow', restoreAppearance)

// Mobile keyboards can shrink only the visual viewport, leaving fixed dialogs behind them.
const viewport = window.visualViewport
if (viewport) {
  let frame
  function fitDialog() {
    cancelAnimationFrame(frame)
    frame = requestAnimationFrame(() => {
      const field = document.activeElement
      const dialog = field?.closest('dialog[open]') || $('dialog[open]')
      if (!dialog) return
      dialog.toggleAttribute('data-short', viewport.height < 360 && viewport.scale === 1)
      if (viewport.scale !== 1) {
        dialog.style.removeProperty('--visible-top')
        dialog.style.removeProperty('--visible-height')
        return
      }
      dialog.style.setProperty('--visible-top', viewport.offsetTop + 'px')
      dialog.style.setProperty('--visible-height', viewport.height + 'px')
      if (!field?.matches('dialog input, dialog textarea, dialog select')) return
      const box = dialog.getBoundingClientRect()
      const input = field.getBoundingClientRect()
      if (input.height > box.height - 24) return
      if (input.bottom > box.bottom - 12) dialog.scrollTop += input.bottom - box.bottom + 12
      else if (input.top < box.top + 12) dialog.scrollTop += input.top - box.top - 12
    })
  }
  viewport.addEventListener('resize', fitDialog)
  viewport.addEventListener('scroll', fitDialog)
  document.addEventListener('focusin', fitDialog)
}

const WORKSPACES = [
  ['index', '原稿', 'files', './'],
  ['library', '文献', 'library-big', 'library.html'],
  ['explore', '探索', 'compass', 'explore.html'],
  ['experiments', '実験', 'flask-conical', 'experiments.html'],
  ['research', '研究', 'activity', 'research.html'],
  ['projects', '管理', 'folders', 'projects.html'],
]

export function navigation(active) {
  const nav = $('#sections')
  if (!nav) return
  nav.innerHTML = WORKSPACES.map(
    ([key, title, symbol, href], idx) =>
      `<a href="${href}" title="${title} (${idx + 1})" data-ws="${idx + 1}"${key === active ? ' aria-current="page"' : ''}>${icon(symbol)}${title}${key === active ? '<span class="routeLine"></span>' : ''}</a>`,
  ).join('')
  if (nav.closest('header') && !$('.ce')) {
    nav.parentElement.insertAdjacentHTML(
      'beforeend',
      `<a class="ce" href="/project?view=ce">Overleaf CE ${icon('arrow-up-right')}</a>`,
    )
  }
  if (!nav.parentElement?.classList.contains('wrap')) return
  mountWaybarModules(nav.parentElement)
  if (!$('.theme')) {
    const theme = document.createElement('button')
    theme.className = 'theme icon'
    theme.title = 'ダークモード'
    theme.setAttribute('aria-label', theme.title)
    theme.innerHTML = icon('moon') + icon('sun')
    nav.after(theme)
    const status = nav.parentElement.querySelector('#status')
    if (status) nav.after(status)
    restoreAppearance()
    theme.onclick = () => {
      const dark = root.classList.toggle('night')
      try {
        localStorage.setItem('cairn.theme', dark ? 'dark' : 'light')
      } catch {}
      restoreAppearance()
    }
    const panorama = $('.panorama')
    if (panorama) {
      const header = nav.closest('header')
      new IntersectionObserver(
        ([entry]) => header.classList.toggle('scrolled', entry.intersectionRatio < 0.92),
        { threshold: 0.92 },
      ).observe(panorama)
    }
  }
  const from = window.navigation?.activation?.from?.url || document.referrer
  if (!from || !matchMedia('(prefers-reduced-motion: no-preference)').matches) return
  const previous = new URL(from)
  const link = [...nav.children].find(
    (a) => a.origin === previous.origin && a.pathname === previous.pathname,
  )
  const line = nav.querySelector('.routeLine')
  if (link && line && link !== line.parentElement) {
    const dx = link.offsetLeft - line.parentElement.offsetLeft
    const dy = link.offsetTop - line.parentElement.offsetTop
    line.animate([{ translate: `${dx}px ${dy}px` }, { translate: '0 0' }], {
      duration: 260,
      easing: 'cubic-bezier(.2,.78,.3,1)',
    })
  }
}

export function disclosure(button) {
  if (!button) return
  button.insertAdjacentHTML('beforeend', icon('chevron-down'))
  button.onclick = () =>
    button.setAttribute('aria-expanded', button.getAttribute('aria-expanded') !== 'true')
}

export function el(root, tag, text, cls) {
  const node = document.createElement(tag)
  if (cls) node.className = cls
  node.textContent = text || ''
  root.append(node)
  return node
}

export function authorLine(parent, authors, metadata = '') {
  if (authors.length <= 180) {
    el(parent, 'p', [authors, metadata].filter(Boolean).join(' · '), 'muted')
    return
  }
  const details = el(parent, 'details', '', 'authors')
  const preview = authors.match(/^.{1,80}/su)[0]
  el(details, 'summary', [preview + '… 著者一覧', metadata].filter(Boolean).join(' · '))
  el(details, 'p', authors, 'muted')
}

export async function api(route = '', data, contentType, signal) {
  const options = signal ? { signal } : {}
  if (data !== undefined) {
    options.method = 'POST'
    options.headers = { 'X-Papers': '1' }
    if (contentType) options.headers['Content-Type'] = contentType
    options.body = data instanceof File ? data : JSON.stringify(data)
  }
  const res = await fetch('api' + route, options)
  if (res.ok && res.headers.get('content-type') === 'application/zip') return res
  const value = await res.json().catch(() => null)
  if (signal?.aborted) throw signal.reason
  if (!res.ok || value === null) {
    const message = value?.error || '接続できません。Tailscale を確認してください'
    throw Object.assign(Error(message), { status: res.status })
  }
  if ((route === '' || route === '?refresh') && Array.isArray(value)) {
    cachedPapers = value
    rofiCatalog = null
  }
  return value
}

// One controller per search box. A stale response must never repaint a newer query.
export function latestSearch(route) {
  let active
  return async (data) => {
    active?.abort()
    const controller = (active = new AbortController())
    try {
      const result = await api(route, data, 'application/json', controller.signal)
      if (!controller.signal.aborted) return result
    } catch (e) {
      if (!controller.signal.aborted) throw e
    }
  }
}

export async function request(op, data, project = id) {
  if (!/^[a-f0-9]{24}$/.test(project)) throw Error('原稿の指定が正しくありません')
  return api('/' + project + '/' + op, data)
}

export function say(message, error = false) {
  const box = $('#status')
  if (!box) return
  box.textContent = message
  box.classList.toggle('error', error)
}

export async function edit(hash, file, line) {
  const { doc } = await request('editor', { hash, file, line })
  // CE 6.3 restores the source cursor and first visible line on document open.
  const key = 'doc.position.' + doc
  localStorage.setItem(
    key,
    JSON.stringify({
      ...JSON.parse(localStorage.getItem(key) || '{}'),
      cursorPosition: { row: line - 1, column: 0 },
      firstVisibleLine: Math.max(1, line - 5),
    }),
  )
  location.assign('/project/' + id + '?doc=' + doc)
}

let worker
export async function pdfTask(url, options) {
  const pdfjs = await import('./pdfjs/legacy/build/pdf.min.mjs')
  const asset = (path) => new URL('pdfjs/' + path, location.href).href
  pdfjs.GlobalWorkerOptions.workerSrc = asset('legacy/build/pdf.worker.min.mjs')
  // Reuse one worker across first-page previews, including after a list refresh.
  worker ??= new pdfjs.PDFWorker()
  return pdfjs.getDocument({
    worker,
    url,
    cMapUrl: asset('cmaps/'),
    cMapPacked: true,
    standardFontDataUrl: asset('standard_fonts/'),
    wasmUrl: asset('wasm/'),
    useWasm: false,
    isEvalSupported: false,
    enableXfa: false,
    ...options,
  })
}

export function figure(kind) {
  const symbols = {
    library: 'library-big',
    experiments: 'flask-conical',
    research: 'activity',
    projects: 'folders',
    explore: 'compass',
  }
  return `<span class="emptyGlyph" aria-hidden="true">
    <svg viewBox="0 0 156 72" fill="none" stroke="currentColor" stroke-linecap="round">
      <path d="M5 51Q22 61 42 42T82 37T127 27L149 17" stroke-dasharray="2 4"/>
      <path d="M30 14v10m-5-5h10m85 27v8m-4-4h8"/>
      <circle cx="5" cy="51" r="2"/><circle cx="149" cy="17" r="3"/>
      <circle cx="78" cy="36" r="31" fill="var(--pink-tint)" stroke="none"/>
      <circle cx="78" cy="36" r="25" fill="var(--surface)"/>
    </svg>${icon(symbols[kind])}</span>`
}

// --- Waybar, Rofi Command Launcher & Hyprland Tiling Controller ---

let clockTimer
function updateWaybarClock() {
  const node = $('.waybarClock')
  if (!node || document.hidden) return
  const now = new Date()
  const day = calendarDay(now.toLocaleDateString('sv-SE'))
  const wd = now.toLocaleDateString('en-US', { weekday: 'short' }).toUpperCase()
  const hm = now.toLocaleTimeString('ja-JP', { hour: '2-digit', minute: '2-digit', hour12: false })
  node.dateTime = now.toISOString()
  node.textContent = `${day} ${wd} ${hm}`
}

function mountWaybarModules(bar) {
  if (bar.querySelector('.rofiTrigger')) return
  const anchor = bar.querySelector('#status') || bar.querySelector('.ce') || null
  const frag = document.createElement('template')
  frag.innerHTML =
    `<button type="button" class="monocleTag" hidden title="Monocle 最大化を解除 (f)">[M]</button>` +
    `<button type="button" class="rofiTrigger" aria-label="コマンドランチャーを開く" title="コマンドランチャー (Ctrl+K / Alt+Space)">${icon('command')}<kbd>Ctrl+K</kbd></button>` +
    `<time class="waybarClock"></time>`
  const trigger = frag.content.querySelector('.rofiTrigger')
  const monocle = frag.content.querySelector('.monocleTag')
  trigger.onclick = () => openRofi()
  monocle.onclick = () => toggleMonocle(false)
  if (anchor) {
    bar.insertBefore(monocle, anchor)
    bar.insertBefore(trigger, anchor)
    const ce = bar.querySelector('.ce')
    if (ce) bar.insertBefore(frag.content.querySelector('.waybarClock'), ce)
    else bar.append(frag.content.querySelector('.waybarClock'))
  } else {
    bar.append(frag.content)
  }
  if (bar.querySelector('#sections')) return
  updateWaybarClock()
  clearInterval(clockTimer)
  clockTimer = setInterval(updateWaybarClock, 20000)
}

const KEY_HINTS = [
  ['Ctrl+K / Alt+Space', 'コマンドランチャーを開く'],
  ['1 – 6', 'ワークスペース 1〜6 を切替'],
  ['j / k', 'リスト項目を上下にフォーカス移動'],
  ['Enter', 'フォーカス中の項目を開く・実行'],
  ['h / l', '左右のタイルペイン間でフォーカス移動'],
  ['f', 'フォーカス中タイルの Monocle 最大化を切替'],
  ['/', '画面内のフィルタ・検索欄へ移動'],
  ['?', 'キーバインド一覧を表示'],
  ['Esc', 'ランチャー・ダイアログ・Monocle を解除'],
]

let rofiDialog,
  rofiCatalog,
  rofiEntries = [],
  rofiSelected = 0,
  cachedPapers = firstView.papers ?? null,
  papersLoading = false

function collectTiles() {
  const candidates = [
    ...document.querySelectorAll(
      'main .grid > section, main .grid > aside > section, main .grid > aside > .manage, #workspace > section, .desk > nav, .desk > #board, .layout > section, body > main > #source, body > main > #pdf',
    ),
  ].filter((n) => n.offsetParent !== null)
  candidates.forEach((n, i) => {
    if (n.dataset.tile !== String(i)) n.dataset.tile = String(i)
  })
  if (candidates.length && !candidates.some((n) => n.dataset.tileActive === 'true')) {
    candidates[0].dataset.tileActive = 'true'
  }
  return candidates
}

function setActiveTile(target) {
  const tiles = collectTiles()
  const chosen = tiles.find((t) => t === target || t.contains(target))
  if (!chosen) return
  for (const t of tiles)
    if (t.dataset.tileActive !== String(t === chosen)) t.dataset.tileActive = String(t === chosen)
}

function toggleMonocle(force) {
  const tiles = collectTiles()
  if (tiles.length < 2 && force !== false) return
  const next = typeof force === 'boolean' ? force : !document.body.classList.contains('monocle')
  document.body.classList.toggle('monocle', next)
  const tag = $('.monocleTag')
  if (tag) tag.hidden = !next
}

function collectPageActions() {
  const actions = []
  const seen = new Set()
  const add = (label, symbol, run, hint = 'Action') => {
    const clean = label.replace(/\s+/g, ' ').trim()
    if (!clean || seen.has(clean)) return
    seen.add(clean)
    actions.push({
      kind: 'action',
      icon: symbol,
      title: clean,
      sub: '現在の画面の操作',
      hint,
      keywords: ('> ' + clean + ' action run 操作').toLowerCase(),
      run,
    })
  }
  for (const btn of document.querySelectorAll(
    'main > .heading button, main .tools button.primary, #compact, [data-act="refresh"], #seen, #push, #add, #new, #download',
  )) {
    if (btn.disabled || btn.hidden || btn.offsetParent === null) continue
    const text = btn.textContent.trim() || btn.getAttribute('aria-label') || btn.title
    if (!text) continue
    add(text, 'terminal', () => btn.click())
  }
  if (collectTiles().length >= 2) {
    add(
      document.body.classList.contains('monocle')
        ? 'Monocle 最大化を解除'
        : 'フォーカス中タイルを Monocle 最大化',
      'maximize-2',
      () => toggleMonocle(),
      'f',
    )
  }
  return actions
}

function buildRofiCatalog() {
  const projectSuffix = id && /^[a-f0-9]{24}$/.test(id) ? '&project=' + id : ''
  const wsItems = [
    ...WORKSPACES.map(([key, title, symbol, href], idx) => ({
      kind: 'ws',
      icon: symbol,
      title: `${title}`,
      sub: `Workspace ${idx + 1}`,
      hint: String(idx + 1),
      keywords: `${idx + 1} ${key} ${title} workspace ワークスペース`.toLowerCase(),
      run: () => location.assign(href),
    })),
    {
      kind: 'ws',
      icon: 'clipboard-check',
      title: '主張・投稿版',
      sub: '原稿の抜粋と実験・文献根拠の照合と凍結',
      hint: '6',
      keywords: 'evidence claim freeze 主張 投稿版 根拠 凍結',
      run: () => location.assign('projects.html?tab=evidence' + projectSuffix),
    },
    {
      kind: 'ws',
      icon: 'messages-square',
      title: '査読対応',
      sub: '査読ラウンド・修正差分・回答書出力',
      hint: '6',
      keywords: 'review rebuttal 査読 回答 差分',
      run: () => location.assign('projects.html?tab=reviews' + projectSuffix),
    },
    {
      kind: 'ws',
      icon: 'clipboard-check',
      title: '投稿規定プロファイル',
      sub: '学会・ジャーナルごとの公式規定管理',
      hint: '↗',
      keywords: 'profile venue rules 投稿規定 学会 ページ上限',
      run: () => location.assign('profiles.html' + (id ? '?project=' + id : '')),
    },
    {
      kind: 'ws',
      icon: 'folder-archive',
      title: '投稿用 ZIP',
      sub: 'ソース・匿名版・カメラレディ出力',
      hint: '6',
      keywords: 'submit zip anonymous camera-ready 投稿 匿名',
      run: () => location.assign('projects.html?tab=submit' + projectSuffix),
    },
    {
      kind: 'ws',
      icon: 'hard-drive',
      title: 'バックアップ・バックアップ',
      sub: '検証付きアーカイブの保存と外部ドライブ同期',
      hint: '6',
      keywords: 'backup archive zip バックアップ バックアップ',
      run: () => location.assign('projects.html?tab=backup'),
    },
    {
      kind: 'ws',
      icon: 'arrow-up-right',
      title: 'Overleaf CE プロジェクト一覧',
      sub: 'エディタ側の全体リストを開く',
      hint: 'CE',
      keywords: 'overleaf ce editor エディタ',
      run: () => location.assign('/project?view=ce'),
    },
  ]

  const paperItems = (cachedPapers || [])
    .filter((p) => p.phase !== '保管')
    .flatMap((p) => {
      const baseKw = [p.name, p.tags, p.phase, p.note].filter(Boolean).join(' ').toLowerCase()
      const entries = [
        {
          kind: 'paper',
          icon: 'file-text',
          title: p.name,
          sub: `原稿詳細 · ${p.phase}${p.due ? ' · 締切 ' + calendarDay(p.due) : ''}`,
          hint: '開く',
          keywords: baseKw + ' detail 原稿 設定',
          run: () => location.assign('./?detail=' + p.id),
        },
        {
          kind: 'paper',
          icon: 'pencil-line',
          title: `${p.name} — エディタで編集`,
          sub: 'Overleaf CE エディタ',
          hint: 'Edit',
          keywords: baseKw + ' edit editor 編集 tex',
          run: () => location.assign('/project/' + p.id),
        },
        {
          kind: 'paper',
          icon: 'library-big',
          title: `${p.name} — 参考文献 (BibTeX)`,
          sub: '引用検査・BibTeX 編集',
          hint: 'Bib',
          keywords: baseKw + ' bibtex references 参考文献 引用',
          run: () => location.assign('references.html?project=' + p.id),
        },
        {
          kind: 'paper',
          icon: 'git-compare',
          title: `${p.name} — Git 双方向同期`,
          sub: p.gitLinked ? 'Git 連携済み' : 'Overleaf Cloud との比較・同期',
          hint: 'Git',
          keywords: baseKw + ' git sync 同期',
          run: () => location.assign('git.html?project=' + p.id),
        },
      ]
      if (p.build?.pdfAt) {
        entries.push(
          {
            kind: 'paper',
            icon: 'history',
            title: `${p.name} — PDF 履歴・差分比較`,
            sub: '版ごとのピクセル比較',
            hint: 'Diff',
            keywords: baseKw + ' pdf diff versions 履歴 比較 差分',
            run: () => location.assign('versions.html?project=' + p.id),
          },
          {
            kind: 'paper',
            icon: 'compass',
            title: `${p.name} — SyncTeX`,
            sub: 'TeX 行と PDF 位置の相互ジャンプ',
            hint: 'Sync',
            keywords: baseKw + ' synctex jump ソース 行',
            run: () => location.assign('sync.html?project=' + p.id),
          },
        )
      }
      return entries
    })

  const entries = [...collectPageActions(), ...wsItems, ...paperItems]
  for (const e of entries) e.search = [e.title, e.sub, e.keywords].join(' ').toLowerCase()
  return entries
}

function renderRofiList() {
  if (!rofiDialog) return
  const input = rofiDialog.querySelector('#rofiEntry')
  const prompt = rofiDialog.querySelector('#rofiPrompt')
  const list = rofiDialog.querySelector('#rofiList')
  const raw = input.value.trim()

  for (const b of rofiDialog.querySelectorAll('.rofiModes button')) {
    const mode = b.dataset.mode
    const on =
      (mode === 'keys' && raw.startsWith('?')) ||
      (mode === 'run' && raw.startsWith('>')) ||
      (mode === 'open' && !raw.startsWith('?') && !raw.startsWith('>'))
    b.setAttribute('aria-pressed', String(on))
  }

  if (raw.startsWith('?')) {
    prompt.textContent = 'Keys'
    const q = raw.slice(1).trim().toLowerCase()
    const rows = KEY_HINTS.filter(
      ([k, d]) => !q || k.toLowerCase().includes(q) || d.toLowerCase().includes(q),
    )
    rofiEntries = rows.map(([k, d]) => ({
      icon: 'keyboard',
      title: d,
      sub: '',
      hint: k,
      run: () => rofiDialog.close(),
    }))
  } else {
    const actionsOnly = raw.startsWith('>')
    prompt.textContent = actionsOnly ? 'Run' : 'Open'
    const query = (actionsOnly ? raw.slice(1) : raw).trim().toLowerCase()
    const tokens = query.split(/\s+/).filter(Boolean)
    rofiCatalog ??= buildRofiCatalog()
    rofiEntries = []
    for (const entry of rofiCatalog) {
      if (actionsOnly && entry.kind !== 'action') continue
      if (!tokens.length && entry.kind === 'paper' && entry.hint !== '開く') continue
      if (tokens.every((t) => entry.search.includes(t))) rofiEntries.push(entry)
      if (rofiEntries.length === 32) break
    }
  }

  rofiSelected = Math.max(0, Math.min(rofiSelected, Math.max(0, rofiEntries.length - 1)))
  if (!rofiEntries.length) {
    list.innerHTML = '<div class="rofiEmpty">一致する項目がありません</div>'
    return
  }
  list.innerHTML = rofiEntries
    .map(
      (item, idx) =>
        `<button type="button" class="rofiElement${idx === rofiSelected ? ' selected' : ''}" data-idx="${idx}" role="option" aria-selected="${idx === rofiSelected}">${icon(item.icon)}<span class="rofiText"><strong>${esc(item.title)}</strong>${item.sub ? `<small>${esc(item.sub)}</small>` : ''}</span>${item.hint ? `<kbd>${esc(item.hint)}</kbd>` : ''}</button>`,
    )
    .join('')
  list.querySelector('.rofiElement.selected')?.scrollIntoView({ block: 'nearest' })
}

function selectRofi(delta) {
  if (!rofiEntries.length) return
  const list = rofiDialog.querySelector('#rofiList')
  const old = list.children[rofiSelected]
  old.classList.remove('selected')
  old.setAttribute('aria-selected', 'false')
  rofiSelected = (rofiSelected + delta + rofiEntries.length) % rofiEntries.length
  const next = list.children[rofiSelected]
  next.classList.add('selected')
  next.setAttribute('aria-selected', 'true')
  next.scrollIntoView({ block: 'nearest' })
}

function ensureRofiDialog() {
  if (rofiDialog) return rofiDialog
  rofiDialog = document.createElement('dialog')
  rofiDialog.id = 'rofiLauncher'
  rofiDialog.className = 'rofiWindow'
  rofiDialog.setAttribute('aria-label', 'Cairn ランチャー')
  rofiDialog.innerHTML = `
    <div class="rofiInputbar">
      <span id="rofiPrompt" class="rofiPrompt">Open</span>
      <span class="rofiColon">&gt;</span>
      <input id="rofiEntry" type="text" autocomplete="off" spellcheck="false" aria-label="コマンドまたは移動先を入力" placeholder="ワークスペース・原稿・操作を検索" />
    </div>
    <div class="rofiModes" role="group" aria-label="ランチャーモード">
      <button type="button" data-mode="open" aria-pressed="true">Open</button>
      <button type="button" data-mode="run" aria-pressed="false">Run &gt;</button>
      <button type="button" data-mode="keys" aria-pressed="false">Keys ?</button>
    </div>
    <div id="rofiList" class="rofiListview" role="listbox" aria-label="候補一覧"></div>
  `
  document.body.append(rofiDialog)

  const input = rofiDialog.querySelector('#rofiEntry')
  input.addEventListener('input', () => {
    rofiSelected = 0
    renderRofiList()
  })
  input.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown' || (e.ctrlKey && e.key === 'n') || (e.key === 'Tab' && !e.shiftKey)) {
      e.preventDefault()
      selectRofi(1)
    } else if (
      e.key === 'ArrowUp' ||
      (e.ctrlKey && e.key === 'p') ||
      (e.key === 'Tab' && e.shiftKey)
    ) {
      e.preventDefault()
      selectRofi(-1)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      const chosen = rofiEntries[rofiSelected]
      if (chosen) {
        rofiDialog.close()
        chosen.run()
      }
    }
  })

  rofiDialog.querySelector('.rofiModes').addEventListener('click', (e) => {
    const btn = e.target.closest('[data-mode]')
    if (!btn) return
    const mode = btn.dataset.mode
    input.value = mode === 'keys' ? '?' : mode === 'run' ? '>' : ''
    rofiSelected = 0
    renderRofiList()
    input.focus()
  })

  rofiDialog.querySelector('#rofiList').addEventListener('click', (e) => {
    const row = e.target.closest('.rofiElement')
    if (!row) return
    const chosen = rofiEntries[Number(row.dataset.idx)]
    if (chosen) {
      rofiDialog.close()
      chosen.run()
    }
  })

  rofiDialog.addEventListener('click', (e) => {
    if (e.target === rofiDialog) rofiDialog.close()
  })
  return rofiDialog
}

export function openRofi(initial = '') {
  const dlg = ensureRofiDialog()
  if (dlg.open && !initial) {
    dlg.close()
    return
  }
  const openModal = [...document.querySelectorAll('dialog[open]')].find((d) => d !== dlg)
  if (openModal) openModal.close()
  const input = dlg.querySelector('#rofiEntry')
  rofiCatalog = null
  input.value = initial
  rofiSelected = 0
  renderRofiList()
  if (!dlg.open) dlg.showModal()
  input.focus()
  input.setSelectionRange(input.value.length, input.value.length)

  if (!cachedPapers && !papersLoading) {
    papersLoading = true
    api()
      .then((list) => {
        if (Array.isArray(list)) {
          cachedPapers = list
          if (dlg.open) renderRofiList()
        }
      })
      .catch(() => {})
      .finally(() => {
        papersLoading = false
      })
  }
}

function selectableRows() {
  const tiles = collectTiles()
  const activeTile =
    tiles.find((t) => t.dataset.tileActive === 'true') || document.querySelector('main')
  if (!activeTile) return []
  return [
    ...activeTile.querySelectorAll(
      '#list .row, .indexEntry, #cards article, .lineup:not(.head), #results .entry, #inbox .message, #studies button, #library article, #content > .panel, #content > article',
    ),
  ].filter((n) => n.offsetParent !== null)
}

function moveRowFocus(delta) {
  const rows = selectableRows()
  if (!rows.length) return
  let idx = rows.findIndex((r) => r.dataset.rofiFocus === 'true')
  idx =
    idx < 0
      ? delta > 0
        ? 0
        : rows.length - 1
      : Math.max(0, Math.min(rows.length - 1, idx + delta))
  for (const r of document.querySelectorAll('[data-rofi-focus="true"]')) delete r.dataset.rofiFocus
  const target = rows[idx]
  target.dataset.rofiFocus = 'true'
  target.scrollIntoView({ block: 'nearest' })
}

function activateFocusedRow() {
  const row = document.querySelector('[data-rofi-focus="true"]')
  if (!row || row.offsetParent === null) return false
  const hit = row.matches('button, a')
    ? row
    : row.querySelector(
        '.title, .name, .runlink, .lineup button, [data-edit], [data-claim], button, a',
      )
  if (hit) {
    hit.click()
    return true
  }
  return false
}

function moveTileFocus(delta) {
  const tiles = collectTiles()
  if (tiles.length < 2) return
  const idx = Math.max(
    0,
    tiles.findIndex((t) => t.dataset.tileActive === 'true'),
  )
  const next = tiles[(idx + delta + tiles.length) % tiles.length]
  setActiveTile(next)
  next.scrollIntoView({ block: 'nearest' })
}

function initCompositor() {
  if ($('#report') && !$('header')) return
  const subBar = $('header .wrap') || $('header .bar') || $('header')
  if (subBar && !subBar.querySelector('.rofiTrigger')) mountWaybarModules(subBar)

  collectTiles()
  document.addEventListener('pointerdown', (e) => setActiveTile(e.target), { passive: true })
  document.addEventListener('focusin', (e) => setActiveTile(e.target))

  // Backdrop click closes standard Rofi-styled modal dialogs cleanly when clicking outside box
  document.addEventListener('click', (e) => {
    const dlg = e.target
    if (dlg instanceof HTMLDialogElement && dlg.open && e.target === dlg) {
      const rect = dlg.getBoundingClientRect()
      const inside =
        e.clientX >= rect.left &&
        e.clientX <= rect.right &&
        e.clientY >= rect.top &&
        e.clientY <= rect.bottom
      if (!inside) dlg.close()
    }
  })

  window.addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      openRofi()
      return
    }
    if (e.altKey && e.code === 'Space') {
      e.preventDefault()
      openRofi()
      return
    }
    const anyDialogOpen = !!document.querySelector('dialog[open]')
    if (e.key === 'Escape' && !anyDialogOpen && document.body.classList.contains('monocle')) {
      toggleMonocle(false)
      return
    }
    if (anyDialogOpen) return
    const tag = e.target?.tagName
    if (
      tag === 'INPUT' ||
      tag === 'TEXTAREA' ||
      tag === 'SELECT' ||
      e.target?.isContentEditable ||
      e.ctrlKey ||
      e.metaKey ||
      e.altKey
    )
      return

    if (e.key >= '1' && e.key <= '6') {
      const ws = WORKSPACES[Number(e.key) - 1]
      if (ws) {
        e.preventDefault()
        location.assign(ws[3])
      }
      return
    }
    if (e.key === '/') {
      const searchInput = $(
        '#search, #filter, #searchTerm, #q, #query, .filters input[type="search"], #lookup input',
      )
      if (searchInput && searchInput.offsetParent !== null) {
        e.preventDefault()
        searchInput.focus()
        searchInput.select?.()
      } else {
        e.preventDefault()
        openRofi()
      }
      return
    }
    if (e.key === '?') {
      e.preventDefault()
      openRofi('?')
      return
    }
    if (e.key === 'j') {
      e.preventDefault()
      moveRowFocus(1)
    } else if (e.key === 'k') {
      e.preventDefault()
      moveRowFocus(-1)
    } else if (e.key === 'h') {
      e.preventDefault()
      moveTileFocus(-1)
    } else if (e.key === 'l') {
      e.preventDefault()
      moveTileFocus(1)
    } else if (e.key === 'f') {
      if (collectTiles().length >= 2) {
        e.preventDefault()
        toggleMonocle()
      }
    } else if (e.key === 'Enter' && e.target === document.body) {
      if (activateFocusedRow()) e.preventDefault()
    }
  })
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', initCompositor, { once: true })
} else {
  queueMicrotask(initCompositor)
}
