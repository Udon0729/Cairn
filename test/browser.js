import { analyze, parseBib, replaceEntry } from '../public/bibtex.js'
import { markChanges } from '../public/pixels.js'
import { alphaCandidates } from '../public/alpha.js'
import { api, request, esc, navigation, disclosure, authorLine, latestSearch, date, dueField, initialData } from '../public/source.js'

const report = document.querySelector('#report')
report.textContent = ''
const assert = (value) => { if (!value) throw new Error('Assertion failed') }
assert.equal = (a, b) => assert(a === b)
assert.deepEqual = (a, b) => assert.equal(JSON.stringify(a), JSON.stringify(b))
assert.throws = (fn) => {
  try { fn() } catch { return }
  throw new Error('Expected an exception')
}
function test(name, fn) {
  fn()
  report.textContent += name + ' OK\n'
}
test('initial data is available only once and removed from the document', () => {
  assert.equal(document.querySelector('#first-view'), null)
  assert.equal(initialData('missing'), undefined)
  assert.deepEqual(initialData('sample'), [1, 2])
  assert.equal(initialData('sample'), undefined)
})
test('navigation marks one current page and compact controls toggle in both directions', () => {
  const nav = document.createElement('nav')
  nav.id = 'sections'
  const header = document.createElement('header')
  header.append(nav)
  document.body.append(header)
  navigation('index')
  navigation('experiments')
  assert.equal(nav.querySelectorAll('[aria-current]').length, 1)
  assert.equal(nav.querySelector('[aria-current]').getAttribute('href'), 'experiments.html')
  assert.deepEqual([...nav.querySelectorAll('a')].map(a => a.textContent), ['原稿', '文献', '探索', '実験', '研究', '管理'])
  assert.equal(nav.querySelectorAll('img[alt=""]').length, 6)
  assert.equal(nav.querySelector('.routeLine').parentElement.getAttribute('aria-current'), 'page')
  assert.equal(header.querySelectorAll('a[href="/project?view=ce"]').length, 1)
  header.remove()

  const button = document.createElement('button')
  button.setAttribute('aria-expanded', 'false')
  disclosure(button)
  for (const expected of ['true', 'false']) {
    button.click()
    assert.equal(button.getAttribute('aria-expanded'), expected)
  }
})
test('calendar dates are year-first and submissions keep ISO dates', () => {
  assert.equal(date('2028-02-29'), '2028/02/29')
  assert.equal(date(new Date(2026, 0, 2, 3, 4)), '2026/01/02 03:04')
  const form = document.createElement('form')
  form.innerHTML = dueField('2026-01-09', '締切')
  document.body.append(form)
  const [text, picker] = form.querySelectorAll('input')
  const input = (node, value) => {
    node.value = value
    node.dispatchEvent(new Event('input', { bubbles: true }))
  }
  assert.equal(text.value, '2026/01/09')
  input(text, '2026/02/29')
  assert(!form.checkValidity())
  input(text, '20280229')
  assert(form.checkValidity())
  assert.equal(text.value, '2028/02/29')
  assert.equal(new FormData(form).get('due'), '2028-02-29')
  input(picker, '2027-11-05')
  assert.equal(text.value, '2027/11/05')
  input(text, '')
  assert.equal(new FormData(form).get('due'), '')
  form.remove()
})
test('long author lists keep the full text behind a compact citation', () => {
  const card = document.createElement('article')
  const authors = 'Smith and '.repeat(500) + 'Jones'
  authorLine(card, authors, '2026')
  const details = card.querySelector('details')
  assert(!details.open)
  assert(details.querySelector('summary').textContent.endsWith('2026'))
  assert.equal(details.querySelector('p').textContent, authors)
})
const id = 'a'.repeat(24)
const calls = []
const original = window.fetch
try {
  window.fetch = async (...args) => {
    calls.push(args)
    return Response.json({})
  }
  await request('versions', undefined, id)
  await request('references', {}, 'b'.repeat(24))
  const file = new File(['test'], 'paper.pdf')
  await api('/library/inspect', file, 'application/pdf')
  const post = { method: 'POST', headers: { 'X-Papers': '1' } }
  assert.deepEqual(calls, [
    ['api/' + id + '/versions', {}],
    ['api/' + 'b'.repeat(24) + '/references', { ...post, body: '{}' }],
    ['api/library/inspect', { ...post, headers: { 'X-Papers': '1', 'Content-Type': 'application/pdf' }, body: file }],
  ])
  const error = await request('proposal', undefined, '../').catch(e => e)
  assert(error.message.includes('原稿の指定') && calls.length === 3)
  window.fetch = async () => Response.json({ error: 'stale' }, { status: 409 })
  const stale = await api('/experiments', {}).catch(e => e)
  assert(stale.status === 409 && stale.message === 'stale')
  assert.equal(esc(`<&>"'`), '&lt;&amp;&gt;&quot;&#39;')
  const zip = new Response('PK', { headers: { 'content-type': 'application/zip' } })
  window.fetch = async () => zip
  assert.equal(await api('/backup', { op: 'download' }), zip)
  assert(!zip.bodyUsed)
  const requests = []
  window.fetch = (_, options) => new Promise(resolve => requests.push({ ...options, resolve }))
  const search = latestSearch('/library/search')
  const dashboard = latestSearch('/research')
  const first = search({ q: '論' })
  const independent = dashboard({ q: '測定' })
  const last = search({ q: '論文' })
  assert(requests[0].signal.aborted && !requests[1].signal.aborted)
  requests[2].resolve(Response.json({ total: 1 }))
  requests[1].resolve(Response.json({ total: 2 }))
  requests[0].resolve(Response.json({ total: 3 }))
  assert.equal((await last).total, 1)
  assert.equal((await independent).total, 2)
  assert.equal(await first, undefined)
} finally {
  window.fetch = original
}
report.textContent += 'API OK\n'
const database = String.raw`% @article{ignored,title={old}}
@string{prefix="test"}
@comment{ignored}
@article{a,
  title = {Research on {TeX}, part {I}},
  author = "Smith, J.", year=2024, doi={10.1234/abc},
  crossref={proceedings}
}
@proceedings(proceedings, title="Conference")
@book{b,title={Book}}
@misc{free,title={Unused}}
`
test('BibTeX parsing preserves file offsets, directives and nested values', () => {
  const { entries, warnings } = parseBib(database)
  assert.equal(entries.length, 4)
  assert.deepEqual(warnings, [])
  assert.equal(entries[0].title, 'Research on TeX, part I')
  assert.equal(entries[0].author, 'Smith, J.')
  assert.equal(entries[0].doi, '10.1234/abc')
  assert.equal(entries[0].year, '2024')
  assert.equal(entries[0].line, 4)
  assert.equal(entries[1].title, 'Conference')
  assert.equal(database.slice(entries[2].begin, entries[2].end), '@book{b,title={Book}}')
})
test('citation scan handles multiple keys, notes, manual references, duplicates and literal examples', () => {
  const { entries, missing } = analyze({
    'refs.bib': database,
    'second.bib': '@book{a,title="Duplicate"}',
    'main.tex': String.raw`% \cite{free}
\citep*[see][p. 2]{a,
 b}
\textcite{a}
\parencites[see]{b}[p. 5]{missing}
\bibitem{manual} Example
\cite{manual}
\verb|\cite{free}|
\begin{verbatim}
\cite{free}
\end{verbatim}
\% \cite{a}
`,
  })
  assert.deepEqual(
    entries.filter((e) => e.unused).map((e) => e.key),
    ['free'],
  )
  assert.deepEqual(
    entries.filter((e) => e.duplicate).map((e) => e.file),
    ['refs.bib', 'second.bib'],
  )
  assert.deepEqual(
    entries[0].uses.map((r) => r.line),
    [2, 4, 12],
  )
  assert.equal(entries[2].uses.length, 2)
  assert.deepEqual(
    missing.map((e) => e.key),
    ['missing'],
  )
  assert.equal(missing[0].uses[0].line, 5)
})
test('nocite, crossrefs and incomplete scans protect entries from cleanup', () => {
  for (const [tex, omitted] of [
    ['\\nocite{*}', []],
    ['\\cite{\\key}', []],
    ['', ['large.tex']],
  ]) {
    const result = analyze({ 'refs.bib': database, 'main.tex': tex }, omitted)
    assert(!result.entries.some((e) => e.unused))
  }
  const { entries } = analyze({ 'refs.bib': database, 'main.tex': '\\nocite{b}' })
  assert(!entries[1].unused)
  assert(!entries[2].unused)
  assert(parseBib('@book{open, title={test}').warnings.length)
})
test('reference edits preserve unrelated text and reject unsafe replacements', () => {
  const files = { 'refs.bib': database, 'main.tex': '\\cite{b}' }
  const { entries } = analyze(files)
  assert.equal(
    replaceEntry(files, 'refs.bib', entries[3], ''),
    database.replace('@misc{free,title={Unused}}', ''),
  )
  assert.throws(() => replaceEntry(files, 'refs.bib', entries[2], ''))
  assert.throws(() => replaceEntry(files, 'refs.bib', entries[2], '@book{renamed,title="New"}'))
  assert.throws(() => replaceEntry(files, 'refs.bib', null, '@book{a,title="Duplicate"}'))
  assert.throws(() =>
    replaceEntry(files, 'refs.bib', null, '@book{c,title="New"} @article{d,title="Other"}'),
  )
  assert.equal(
    replaceEntry({}, 'references.bib', null, '@book{c,title="New"}'),
    '@book{c,title="New"}\n',
  )
})
test('pixel overlay marks additions and removals while keeping matching text grey', () => {
  const a = Uint8ClampedArray.from([255, 255, 255, 255, 0, 0, 0, 255, 14, 14, 14, 255])
  const b = Uint8ClampedArray.from([0, 0, 0, 255, 255, 255, 255, 255, 16, 16, 16, 255])
  assert.equal(markChanges(a, b), 2)
  assert(b[1] > b[0] && b[4] > b[5])
  assert.equal(b[8], b[9])
  assert.equal(b[11], 255)
})
test('alphaXiv candidate extraction handles multiline titles and deduplicates ID + link pairs', () => {
  const list = alphaCandidates(
    '1. [ID=2301.12345] **Test\n  Example** (https://www.alphaxiv.org/abs/2301.12345?utm_source=alphaxiv-mcp)\nhttps://alphaxiv.org/overview/2401.00001v2\n[ID=other] https://example.org/abs/2201.00000',
  )
  assert.deepEqual(list, [
    { identifier: '2301.12345', title: 'Test Example' },
    { identifier: '2401.00001v2', title: '' },
  ])
})
if (window.visualViewport) {
  const dialog = document.createElement('dialog')
  dialog.innerHTML = '<form id="create"><label>原稿名<input autofocus></label><label>テンプレート<select></select></label><button>作成</button></form>'
  document.body.append(dialog)
  const viewport = window.visualViewport
  const frame = () => new Promise(resolve => requestAnimationFrame(resolve))
  try {
    dialog.showModal()
    dialog.getAnimations().forEach(animation => animation.finish())
    Object.defineProperties(viewport, {
      height: { value: 260, configurable: true },
      offsetTop: { value: 35, configurable: true },
      scale: { value: 1, configurable: true },
    })
    viewport.dispatchEvent(new Event('resize'))
    // A focus event can reschedule fitDialog during the first animation frame.
    for (let attempt = 0; attempt < 8 && !dialog.hasAttribute('data-short'); attempt++) await frame()
    test('the focused field and action fit above the keyboard in a panned viewport', () => {
      const box = dialog.getBoundingClientRect()
      assert(box.top >= 35 && box.bottom <= 295)
      assert.equal(document.activeElement, dialog.querySelector('input'))
      assert(document.activeElement.getBoundingClientRect().top >= box.top)
      assert(dialog.querySelector('button').getBoundingClientRect().bottom <= box.bottom)
    })
  } finally {
    delete viewport.height
    delete viewport.offsetTop
    delete viewport.scale
    dialog.close()
    dialog.remove()
  }
}
report.textContent += 'All checks passed'
