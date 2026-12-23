import { markChanges } from './pixels.js'

import { $, date, api, base, id, params, request, pdfTask } from './source.js'
const preview = params.get('preview')
const leftLabel = preview ? '原稿' : '旧版'
const rightLabel = preview ? '修正案' : '新版'
const viewport = $('#viewport'),
  sheets = $('#sheets')
const before = $('#before'),
  after = $('#after')
const buttons = [...document.querySelectorAll('[data-mode]')]
const cache = new Map()
const changes = new Map()
const jump = $('#jump')
let scanning = false
let editions = [],
  mode = 'single',
  page = 1,
  zoom = 1,
  total = 1,
  revision = 0,
  rendering = false

function status(message, error = false) {
  $('#statusText').textContent = message
  $('#statusText').classList.toggle('error', error)
}

function pdf(index) {
  return base + editions[index].key + '.pdf'
}

async function open(index) {
  if (!cache.has(index)) cache.set(index, await pdfTask(pdf(index)))
  return cache.get(index).promise
}

function release() {
  for (const canvas of sheets.querySelectorAll('canvas')) canvas.width = canvas.height = 0
  sheets.replaceChildren()
}

function resize() {
  const columns = mode === 'split' ? 2 : 1
  const margin = matchMedia('(max-width:760px)').matches ? 12 : 24
  const gap = columns === 2 ? (margin === 12 ? 8 : 14) : 0
  const w = Math.floor(Math.min(900, (viewport.clientWidth - margin - gap) / columns) * zoom)
  for (const child of sheets.children) {
    child.style.width = w + 'px'
    child.style.height = Math.round(w * Number(child.dataset.ratio)) + 'px'
  }
}

async function paint(ticket) {
  const indices =
    mode === 'single' ? [Number(after.value)] : [Number(before.value), Number(after.value)]
  for (const [key, task] of cache) {
    if (!indices.includes(key)) {
      cache.delete(key)
      await task.destroy()
    }
  }
  const docs = await Promise.all(indices.map(open))
  if (ticket !== revision) return
  total = Math.max(...docs.map((doc) => doc.numPages))
  page = Math.max(1, Math.min(page, total))
  $('#page').value = page
  $('#page').max = total
  $('#total').textContent = '/ ' + total
  $('#prev').disabled = page <= 1
  $('#next').disabled = page >= total
  const pages = await Promise.all(
    docs.map((doc) => (page > doc.numPages ? null : doc.getPage(page))),
  )
  if (ticket !== revision) return
  await withSheets(pages, ticket, (canvases) => {
    // Keep the current page visible until its replacement can be drawn in the same frame.
    release()
    let description = ''
    if (!pages[0]) description = leftLabel + 'にはこのページがありません'
    else if (pages.length === 2 && !pages[1])
      description = rightLabel + 'にはこのページがありません'
    else if (mode === 'single')
      description =
        editions.length === 1 ? '次の PDF を生成すると比較できます' : '選択した版を表示中'
    else if (mode === 'split') description = '左　' + leftLabel + '　／　右　' + rightLabel
    if (mode === 'diff') {
      const [old, newer] = canvases
      const current = pixels(newer)
      const count = markChanges(pixels(old).data, current.data)
      changes.set(page, !!count || !pages[0] || !pages[1])
      newer.getContext('2d').putImageData(current, 0, 0)
      newer.setAttribute('aria-label', '差分 ' + page + 'ページ')
      sheets.append(newer)
      if (!description) description = count ? 'このページに差分あり' : 'このページに差分なし'
    } else {
      canvases.forEach((c, i) => {
        if (pages[i]) {
          c.setAttribute(
            'aria-label',
            (mode === 'single' ? '選択した版' : i ? rightLabel : leftLabel) + ' ' + page + 'ページ',
          )
          sheets.append(c)
        } else {
          const gap = document.createElement('div')
          gap.className = 'gap'
          gap.dataset.ratio = c.dataset.ratio
          gap.textContent = 'ページなし'
          sheets.append(gap)
        }
      })
    }
    resize()
    viewport.scrollTo(0, 0)
    status(description)
    jump.hidden = mode === 'single' || total < 2
  })
}

async function withSheets(pages, ticket, consume) {
  const views = pages.map((p) => p?.getViewport({ scale: 1 }))
  const width = Math.max(...views.map((v) => v?.width || 0)),
    height = Math.max(...views.map((v) => v?.height || 0))
  // Both versions use the same physical scale. Bound the pair of canvases on mobile.
  const scale = Math.min(1536 / width, 2304 / height, Math.sqrt(3000000 / (width * height)))
  const canvases = []
  try {
    for (const p of pages) {
      const c = document.createElement('canvas')
      canvases.push(c)
      c.width = Math.ceil(width * scale)
      c.height = Math.ceil(height * scale)
      c.dataset.ratio = c.height / c.width
      const ctx = c.getContext('2d', { alpha: false, willReadFrequently: mode === 'diff' })
      ctx.fillStyle = '#fff'
      ctx.fillRect(0, 0, c.width, c.height)
      if (p) await p.render({ canvasContext: ctx, viewport: p.getViewport({ scale }) }).promise
      if (ticket !== revision) return
    }
    consume(canvases)
  } finally {
    for (const c of canvases) if (!c.isConnected) c.width = c.height = 0
    for (const p of pages) p?.cleanup()
  }
}

function pixels(c) {
  return c.getContext('2d').getImageData(0, 0, c.width, c.height)
}

// Search only on request and release the scanned canvases one page at a time.
async function nextChange() {
  if (scanning) {
    scanning = false
    refresh()
    return
  }
  const ticket = revision
  scanning = true
  jump.textContent = '検索を中止'
  try {
    const docs = await Promise.all([open(Number(before.value)), open(Number(after.value))])
    for (let step = 1; step < total; step++) {
      if (ticket !== revision) return
      const n = ((page + step - 1) % total) + 1
      if (!changes.has(n)) {
        status(n + ' / ' + total + ' ページを確認中…')
        if (docs.some((doc) => doc.numPages < n)) changes.set(n, true)
        else {
          const pages = await Promise.all(docs.map((doc) => doc.getPage(n)))
          if (ticket !== revision) return
          await withSheets(pages, ticket, ([a, b]) => {
            changes.set(n, markChanges(pixels(a).data, pixels(b).data) > 0)
          })
        }
      }
      if (ticket !== revision) return
      if (changes.get(n)) return navigate(n)
    }
    status('ほかのページに差分はありません')
  } catch {
    if (ticket === revision) status('差分を検索できませんでした', true)
  } finally {
    if (ticket === revision) {
      scanning = false
      jump.textContent = '次の差分'
    }
  }
}

async function refresh() {
  revision++
  scanning = false
  jump.hidden = true
  jump.textContent = '次の差分'
  $('#base').hidden = mode === 'single'
  $('#legend').hidden = mode !== 'diff'
  $('label[for=after]').textContent = mode === 'single' ? '表示する版' : rightLabel
  for (const b of buttons) {
    b.setAttribute('aria-pressed', b.dataset.mode === mode)
    b.disabled = editions.length < 2 && b.dataset.mode !== 'single'
  }
  for (const [sel, a] of [
    [before, $('#downloadBefore')],
    [after, $('#downloadAfter')],
  ]) {
    const index = Number(sel.value)
    a.href = pdf(index)
    a.download = preview
      ? index
        ? 'original.pdf'
        : 'proposed.pdf'
      : 'cairn-v' + (editions.length - index) + '.pdf'
  }
  const selected = editions[Number(after.value)]
  $('#sync').hidden = !selected?.sync || mode !== 'single'
  if (selected?.sync) $('#sync').href = 'sync.html?project=' + id + '&version=' + selected.key
  if (rendering) return
  rendering = true
  const pending = setTimeout(() => status('読み込み中…'), 250)
  try {
    let ticket
    do {
      ticket = revision
      try {
        await paint(ticket)
      } catch {
        if (ticket === revision) {
          release()
          for (const t of cache.values()) t.destroy().catch(() => {})
          cache.clear()
          status('表示できません。保存ボタンから PDF を取得してください。', true)
        }
      }
    } while (ticket !== revision)
  } finally {
    clearTimeout(pending)
    rendering = false
  }
}

function selectMode(next, changed) {
  changes.clear()
  mode = next
  const comparing = mode !== 'single'
  if (comparing && Number(before.value) <= Number(after.value)) {
    if (changed === before) after.value = Number(before.value) - 1
    else if (Number(after.value) === editions.length - 1) {
      before.value = after.value
      after.value = Number(after.value) - 1
    } else before.value = Number(after.value) + 1
  }
  after.options[editions.length - 1].disabled = comparing
  refresh()
}

function navigate(n) {
  page = Math.max(1, Math.min(total, Math.floor(n) || 1))
  refresh()
}

function magnify(value) {
  zoom = Math.min(4, Math.max(0.5, value))
  $('#fit').textContent = Math.round(zoom * 100) + '%'
  $('#in').disabled = zoom >= 4
  $('#out').disabled = zoom <= 0.5
  const centre = (viewport.scrollLeft + viewport.clientWidth / 2) / viewport.scrollWidth
  const top = viewport.scrollTop / viewport.scrollHeight
  resize()
  viewport.scrollTo(
    centre * viewport.scrollWidth - viewport.clientWidth / 2,
    top * viewport.scrollHeight,
  )
}

async function start() {
  if (!/^[a-f0-9]{24}$/.test(id)) throw Error()
  $('#back').href = './?detail=' + id
  const [list, response] = await Promise.all([
    api('?choices'),
    request(preview ? 'proposal' : 'versions'),
  ])
  const project = list.find((p) => p.id === id)
  $('#title').textContent = project.name
  document.title = project.name + ' • PDF 履歴・比較'
  if (preview) {
    if (preview !== response.preview?.key)
      return status('プレビューの有効期限が切れました。原稿から修正案を開き直してください。', true)
    $('label[for=before]').textContent = leftLabel
    $('#legend span:first-child').textContent = leftLabel + 'のみ'
    $('#legend span:last-child').textContent = rightLabel + 'のみ'
    $('#downloadBefore').title = '原稿を保存'
    $('#downloadBefore').setAttribute('aria-label', '原稿を保存')
    $('#back').textContent = '修正案に戻る'
    $('#back').href += '&review=' + response.key
    $('h1').textContent = '承認前の PDF 比較'
    document.title = project.name + ' • 承認前の PDF 比較'
    $('#title').textContent =
      project.name + ' · ' + response.preview.main + ' · ' + response.preview.compiler
    editions = [
      { key: 'preview-' + preview + '-proposed', name: '修正案（未承認）' },
      { key: 'preview-' + preview + '-original', name: '元の原稿' },
    ]
  } else editions = response
  if (!editions.length) return status('原稿の詳細から最初の PDF を生成してください。')
  editions.forEach((entry, index) => {
    const stamp = date(entry.date, true)
    const label =
      'v' +
      (editions.length - index) +
      '　' +
      stamp +
      (entry.pages ? ' · ' + entry.pages + '頁' : '')
    for (const sel of [before, after]) sel.add(new Option(entry.name || label, index))
  })
  before.options[0].disabled = true
  before.value = editions.length > 1 ? 1 : 0
  after.value = 0
  $('.controls').hidden = false
  for (const b of buttons) b.onclick = () => selectMode(b.dataset.mode)
  for (const sel of [before, after]) sel.onchange = () => selectMode(mode, sel)
  jump.onclick = nextChange
  $('#prev').onclick = () => navigate(page - 1)
  $('#next').onclick = () => navigate(page + 1)
  $('#page').onchange = (e) => navigate(Number(e.target.value))
  $('#page').onkeydown = (e) => {
    if (e.key === 'Enter') e.target.blur()
  }
  $('#fit').onclick = () => magnify(1)
  $('#out').onclick = () => magnify(zoom - 0.25)
  $('#in').onclick = () => magnify(zoom + 0.25)
  window.addEventListener('keydown', (e) => {
    if (e.target.matches('select,input') || e.metaKey || e.ctrlKey || e.altKey) return
    if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
      e.preventDefault()
      navigate(page + (e.key === 'ArrowRight' ? 1 : -1))
    }
  })
  new ResizeObserver(resize).observe(viewport)
  selectMode(
    editions.length < 2 ? 'single' : matchMedia('(max-width:760px)').matches ? 'diff' : 'split',
  )
}
start().catch(() => status('履歴を取得できません。原稿の詳細から開き直してください。', true))
