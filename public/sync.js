import { $, date, params, id, base, request, edit, say, pdfTask } from './source.js'
const file = $('#file'),
  line = $('#line'),
  page = $('#page'),
  marker = $('#marker'),
  sheet = $('#sheet'),
  pages = $('#scroll'),
  lines = $('#lines')
let key,
  files,
  hash,
  doc,
  view,
  number,
  zoom = 1,
  busy = false
const hint = '保存版のソース行または PDF の本文をタップすると、対応する位置に移動します。'
async function run(fn) {
  if (busy) return
  busy = true
  file.disabled = true
  const pending = setTimeout(() => say('読み込み中…'), 250)
  try {
    await fn()
  } catch (e) {
    say(e.message, true)
  } finally {
    clearTimeout(pending)
    busy = false
    file.disabled = false
  }
}
function select(n, scroll = true) {
  const target = lines.children[n - 1]
  if (!target) throw Error('行番号を確認してください')
  lines.querySelector('.current')?.classList.remove('current')
  target.classList.add('current')
  line.value = n
  if (scroll)
    lines.scrollTop +=
      target.getBoundingClientRect().top -
      lines.getBoundingClientRect().top -
      lines.clientHeight / 2 +
      18
  $('#edit').disabled = false
}
function showFile(name) {
  file.value = name
  const rows = files[name].split(/\r?\n/)
  const fragment = document.createDocumentFragment()
  for (const [i, text] of rows.entries()) {
    const el = document.createElement('button')
    el.dataset.line = i + 1
    el.textContent = text || ' '
    fragment.append(el)
  }
  lines.replaceChildren(fragment)
  line.max = rows.length
  lines.scrollTop = 0
  select(1, false)
}
async function show(n) {
  if (!Number.isInteger(n) || n < 1 || n > doc.numPages) {
    page.value = number
    throw Error('ページ番号を確認してください')
  }
  const p = await doc.getPage(n)
  const viewport = p.getViewport({ scale: 1 })
  const { width: w, height: h } = viewport
  const scale = Math.min(1800 / w, 2500 / h, Math.sqrt(3600000 / (w * h)))
  const canvas = document.createElement('canvas')
  canvas.width = Math.ceil(w * scale)
  canvas.height = Math.ceil(h * scale)
  await p.render({ canvasContext: canvas.getContext('2d'), viewport: p.getViewport({ scale }) })
    .promise
  p.cleanup()
  sheet.querySelector('canvas').replaceWith(canvas)
  marker.hidden = true
  view = viewport
  page.value = number = n
  $('#prev').disabled = n === 1
  $('#next').disabled = n === doc.numPages
  pages.scrollTo(0, 0)
  say(hint)
}
function align() {
  pages.scrollTop +=
    marker.getBoundingClientRect().top - pages.getBoundingClientRect().top - pages.clientHeight / 2
  pages.scrollLeft +=
    marker.getBoundingClientRect().left -
    pages.getBoundingClientRect().left +
    (marker.offsetWidth - pages.clientWidth) / 2
}
function highlight(x, y, w, h) {
  marker.hidden = false
  Object.assign(marker.style, {
    left: (x / view.width) * 100 + '%',
    top: (y / view.height) * 100 + '%',
    width: (w / view.width) * 100 + '%',
    height: (h / view.height) * 100 + '%',
  })
  align()
}
function forward(n, scroll) {
  run(async () => {
    select(n, scroll)
    marker.hidden = true
    const hit = await request('sync', { key, file: file.value, line: n })
    if (hit.page !== number) await show(hit.page)
    highlight(hit.x, hit.y, hit.width, hit.height)
    say(file.value + ' · ' + n + ' 行 → PDF ' + number + ' ページ')
  })
}
sheet.onclick = (e) =>
  run(async () => {
    const box = sheet.getBoundingClientRect()
    const x = ((e.clientX - box.left) * view.width) / box.width,
      y = ((e.clientY - box.top) * view.height) / box.height
    marker.hidden = true
    const hit = await request('sync', { key, page: number, x, y })
    if (file.value !== hit.file) showFile(hit.file)
    select(hit.line)
    highlight(x - 4, y - 4, 8, 8)
    say('PDF ' + number + ' ページ → ' + hit.file + ' · ' + hit.line + ' 行')
  })
lines.onclick = (e) => {
  if (e.target.dataset.line) forward(Number(e.target.dataset.line), false)
}
$('#find').onclick = () => forward(Number(line.value), true)
line.onkeydown = (e) => {
  if (e.key === 'Enter') $('#find').click()
}
$('#edit').onclick = () => run(() => edit(hash, file.value, Number(line.value)))
$('#prev').onclick = () => run(() => show(number - 1))
$('#next').onclick = () => run(() => show(number + 1))
page.onchange = () => run(() => show(Number(page.value)))
file.onchange = () => {
  showFile(file.value)
  marker.hidden = true
  say(hint)
}
function resize(n) {
  zoom = Math.min(3, Math.max(0.5, n))
  sheet.style.maxWidth = 980 * zoom + 'px'
  sheet.style.width = zoom * 100 + '%'
  $('#fit').textContent = zoom * 100 + '%'
  if (!marker.hidden) align()
}
$('#larger').onclick = () => resize(zoom + 0.25)
$('#smaller').onclick = () => resize(zoom - 0.25)
$('#fit').onclick = () => resize(1)
run(async () => {
  $('#back').href = './?detail=' + id
  const versions = await request('versions')
  const chosen = params.get('version') || versions[0]?.key
  for (const [i, v] of versions.entries()) {
    const option = new Option(
      'v' +
        (versions.length - i) +
        ' · ' +
        date(v.date, true) +
        (v.sync ? '' : '（未対応）'),
      v.key,
    )
    option.disabled = !v.sync
    $('#versions').add(option)
  }
  $('#versions').value = chosen
  $('#versions').onchange = (e) =>
    location.assign('sync.html?project=' + id + '&version=' + e.target.value)
  if (!versions.find((v) => v.key === chosen)?.sync)
    throw Error('この版には SyncTeX 情報がありません。原稿に戻って PDF を生成してください。')
  key = chosen
  const [saved, pdf] = await Promise.all([
    request('sync', { key, source: true }),
    pdfTask(base + key + '.pdf').then((task) => task.promise),
  ])
  files = saved.files
  hash = saved.hash
  for (const f of Object.keys(files).sort(
    (a, b) => Number(/\.tex$/i.test(b)) - Number(/\.tex$/i.test(a)) || a.localeCompare(b),
  ))
    file.add(new Option(f, f))
  if (!file.length) throw Error('表示できるソースがありません')
  showFile(Object.hasOwn(files, 'main.tex') ? 'main.tex' : file.value)
  doc = pdf
  page.max = doc.numPages
  $('#total').textContent = '/ ' + doc.numPages
  await show(1)
  $('main').hidden = false
})
