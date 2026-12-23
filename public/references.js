import { $, calendarDay, api, authorLine, el as child, id, params, request, say, edit } from './source.js'
import { analyze, replaceEntry } from './bibtex.js'
const library = $('#library'),
  dialog = $('dialog'),
  target = $('#target'),
  raw = $('#raw')
let files,
  hash,
  all,
  report,
  current,
  filter = 0,
  limit = 40
const filters = [
  ['文献', (e) => !e.missing],
  ['未使用候補', (e) => e.unused],
  ['重複', (e) => e.duplicate],
  ['未登録', (e) => e.missing],
]
function open(entry) {
  current = entry?.missing ? null : entry
  $('#title').textContent = current ? '文献を編集' : '文献を追加'
  if (current) target.value = current.file
  target.disabled = !!current
  raw.value = current
    ? files[current.file].slice(current.begin, current.end)
    : entry
      ? '@article{' + entry.key + ',\n  title = {},\n  author = {},\n  year = {}\n}'
      : ''
  raw.placeholder = '@article{key,\n  title = {Title},\n  author = {Author},\n  year = {2026}\n}'
  $('#feedback').textContent = ''
  $('#remove').hidden = !current?.unused || current.duplicate
  dialog.showModal()
}
function row(e) {
  const card = child(library, 'article')
  const head = child(card, 'div', '', 'key')
  child(head, 'code', e.key)
  if (e.duplicate) child(head, 'span', '重複', 'error')
  child(head, 'span', e.reason, e.missing ? 'error' : e.unused ? 'warn' : '')
  if (!e.missing) {
    child(card, 'h3', e.title || 'タイトル未設定')
    authorLine(card, e.author || '', [e.year || calendarDay(e.date), e.doi].filter(Boolean).join(' · '))
    child(card, 'small', e.file + ' · ' + e.line + ' 行　@' + e.type)
  }
  if (e.uses.length) {
    const refs = child(card, 'details')
    child(refs, 'summary', '引用箇所を開く（' + e.uses.length + '）')
    refs.ontoggle = () => {
      if (refs.children.length > 1) return
      for (const loc of e.uses)
        child(refs, 'button', loc.file + ' · ' + loc.line + ' 行　\\' + loc.name + ' ↗').onclick =
          async () => {
            try {
              await edit(hash, loc.file, loc.line)
            } catch (err) {
              say(err.message, true)
              window.scrollTo(0, 0)
            }
          }
    }
  }
  const actions = child(card, 'div', '', 'actions')
  if (!e.missing) {
    const copy = child(actions, 'button', '\\cite をコピー')
    copy.onclick = async () => {
      try {
        await navigator.clipboard.writeText('\\cite{' + e.key + '}')
        copy.textContent = 'コピーしました'
      } catch {
        copy.textContent = '\\cite{' + e.key + '}'
      }
    }
  }
  const change = child(actions, 'button', e.missing ? '文献を追加' : 'BibTeX を編集')
  change.disabled = !target.length
  change.onclick = () => open(e)
}
function render(reset = true) {
  if (reset) limit = 40
  const q = $('#query').value.trim().toLowerCase()
  const selected = all.filter(
    (e) => filters[filter][1](e) && e.searchText.includes(q),
  )
  library.replaceChildren()
  for (const entry of selected.slice(0, limit)) row(entry)
  if (!selected.length) child(library, 'p', '該当する文献はありません。', 'blank')
  $('#more').hidden = selected.length <= limit
}
async function propose(remove) {
  const file = target.value
  const submit = $('#submit'),
    del = $('#remove')
  try {
    if (!remove && !raw.value.trim()) throw Error('文献を入力してください')
    const text = replaceEntry(files, file, current, remove ? '' : raw.value)
    if (files[file] === text) throw Error('変更がありません')
    if (text.length >= 250000) throw Error('修正案のサイズ上限です。エディタで編集してください。')
    submit.disabled = del.disabled = true
    $('#feedback').textContent = ''
    await request('bibliography', {
      hash,
      file,
      text,
      summary:
        '参考文献を' + (remove ? '削除' : current ? '編集' : '追加') + '（' + file.slice(0, 200) + '）',
    })
    const { key } = await request('proposal')
    location.assign('./?detail=' + id + '&review=' + key)
  } catch (e) {
    $('#feedback').textContent = e.message
    submit.disabled = del.disabled = false
  }
}
async function start() {
  $('#back').href = './?detail=' + id
  $('#shelf').href = 'library.html?project=' + id
  const source = await request('references', {})
  files = source.files
  hash = source.hash
  report = analyze(files, source.omitted)
  all = [...report.entries, ...report.missing]
  for (const e of all)
    e.searchText = [e.key, e.author, e.title, e.year, e.date, e.doi, e.file].join(' ').toLowerCase()
  const bibs = Object.keys(files).filter((f) => /\.bib$/i.test(f))
  for (const name of bibs) target.add(new Option(name, name))
  if (!bibs.length && !source.omitted.includes('references.bib')) {
    target.add(new Option('references.bib', 'references.bib'))
    $('#newFile').hidden = false
  }
  $('#add').disabled = !target.length
  $('#add').onclick = () => open()
  $('#close').onclick = () => dialog.close()
  $('form').onsubmit = (e) => {
    e.preventDefault()
    propose(false)
  }
  $('#remove').onclick = () => propose(true)
  $('#query').oninput = () => render()
  $('#more').onclick = () => {
    limit += 40
    render(false)
  }
  for (const [i, [label, test]] of filters.entries()) {
    const btn = child($('#filters'), 'button', label + ' ' + all.filter(test).length)
    btn.setAttribute('aria-pressed', i === 0)
    btn.onclick = () => {
      filter = i
      for (const b of $('#filters').children) b.setAttribute('aria-pressed', b === btn)
      render()
    }
  }
  if (report.warnings.length) {
    $('#alerts').hidden = false
    for (const warning of report.warnings) child($('#alerts'), 'p', warning)
  }
  say(
    bibs.length +
      ' ファイル · 文献 ' +
      report.entries.length +
      ' 件' +
      (report.wildcard ? '　\\nocite{*} により全件出力' : '') +
      (report.warnings.length ? '　検査が不完全なため未使用判定を保留しています。' : ''),
  )
  render()
  const paper = params.get('paper')
  if (paper) {
    const p = await api('/library/detail', { id: paper })
    if (p.archived) throw Error('この文献は利用できません')
    if (!target.length) throw Error('書き込み先の BibTeX ファイルがありません')
    open()
    raw.value = p.bib
    if (report.entries.some((e) => e.key === p.key || (p.doi && e.doi?.toLowerCase() === p.doi)))
      $('#feedback').textContent = '同じ引用キーまたは DOI の文献が既にあります。'
  }
}
start().catch((e) => say(e.message, true))
