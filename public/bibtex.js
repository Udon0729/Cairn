// Keep original offsets so editing one entry preserves comments, macros and formatting elsewhere.
function balanced(text, start) {
  const open = text[start],
    close = { '{': '}', '(': ')', '[': ']' }[open]
  let depth = 1,
    quoted = false
  for (let i = start + 1; i < text.length; i++) {
    const c = text[i]
    if (c === '\\') {
      i++
      continue
    }
    if (c === '"' && depth === 1 && open !== '[') {
      quoted = !quoted
      continue
    }
    if (c === '{' || (!quoted && c === open)) {
      depth++
      continue
    }
    if (c === '}' && depth > 1) {
      depth--
      continue
    }
    if (!quoted && c === close && --depth === 0) return i
  }
  return -1
}
function fields(body) {
  const result = {}
  const start = /(?:^|,)\s*([\w-]+)\s*=\s*/g
  let m
  while ((m = start.exec(body))) {
    const a = start.lastIndex
    let b = a,
      value
    if (body[a] === '{') {
      b = balanced(body, a)
      if (b < 0) break
      value = body.slice(a + 1, b++)
    } else if (body[a] === '"') {
      b++
      let depth = 0
      for (; b < body.length; b++) {
        if (body[b] === '\\') {
          b++
          continue
        }
        if (body[b] === '{') depth++
        if (body[b] === '}') depth--
        if (body[b] === '"' && !depth) break
      }
      value = body.slice(a + 1, b++)
    } else {
      while (b < body.length && body[b] !== ',') b++
      value = body.slice(a, b)
    }
    const field = m[1].toLowerCase()
    if (
      [
        'author',
        'title',
        'year',
        'date',
        'doi',
        'crossref',
        'xref',
        'xdata',
        'related',
        'entryset',
      ].includes(field)
    )
      result[field] = value.replace(/[{}]/g, '').replace(/\s+/g, ' ').trim()
    start.lastIndex = b
  }
  return result
}
export function parseBib(text, file = 'references.bib') {
  const entries = [],
    warnings = []
  const head = /@([\w-]+)\s*[{(]/g
  let m,
    prev = 0,
    line = 1
  while ((m = head.exec(text))) {
    const begin = m.index
    if (/^\s*%/.test(text.slice(text.lastIndexOf('\n', begin - 1) + 1, begin))) continue
    const type = m[1].toLowerCase()
    const a = head.lastIndex
    line += text.slice(prev, begin).split('\n').length - 1
    prev = begin
    const end = balanced(text, a - 1)
    if (end < 0) {
      warnings.push(file + ' · ' + line + ' 行の閉じ括弧を確認してください')
      break
    }
    head.lastIndex = end + 1
    if (['string', 'comment', 'preamble'].includes(type)) continue
    const body = text.slice(a, end),
      key = body.split(',', 1)[0].trim()
    if (!key || /[\s{}"=]/.test(key) || !body.includes(',')) {
      warnings.push(file + ' · ' + line + ' 行のキーまたは区切りを確認してください')
      continue
    }
    const info = fields(body.slice(body.indexOf(',') + 1))
    entries.push({ key, file, type, line, begin, end: end + 1, ...info })
  }
  return { entries, warnings }
}

function citations(text, file, record, warnings) {
  const clean = text
    .replace(/\\[\s\S]|%[^\n]*/g, (s) => (s.startsWith('%') ? ' '.repeat(s.length) : s))
    .replace(
      /\\begin\{(verbatim\*?|lstlisting|minted|comment)\}[\s\S]*?\\end\{\1\}|\\verb\*?([^\s])[^\n]*?\2/g,
      (s) => s.replace(/[^\n]/g, ' '),
    )
  const cmd = /\\([a-z]*cite[a-z]*|bibentry|bibitem)\*?\s*/gi
  let match,
    last = 0,
    line = 1
  while ((match = cmd.exec(clean))) {
    if (match.index > 0 && clean[match.index - 1] === '\\') continue
    const name = match[1].toLowerCase()
    if (
      ['citestyle', 'bibpunct', 'citename', 'citefieldformat', 'citetracker', 'citetext'].includes(name)
    )
      continue
    line += clean.slice(last, match.index).split('\n').length - 1
    last = match.index
    let i = cmd.lastIndex
    const skip = () => {
      while (i < clean.length && /\s/.test(clean[i])) i++
    }
    do {
      while (clean[i] === '[' || clean[i] === '(') {
        const end = balanced(clean, i)
        if (end < 0) break
        i = end + 1
        skip()
      }
      if (clean[i] !== '{') break
      const end = balanced(clean, i)
      if (end < 0) break
      const value = clean.slice(i + 1, end)
      if (/[{}\\#]/.test(value))
        warnings.push(file + ' · ' + line + ' 行の動的な引用は手動で確認してください')
      else
        for (const key of value
          .split(',')
          .map((k) => k.trim())
          .filter(Boolean))
          record(key, { name, file, line })
      i = end + 1
      skip()
    } while (name.endsWith('cites') && i < clean.length)
    cmd.lastIndex = i
  }
}

export function analyze(files, omitted = []) {
  const entries = [],
    refs = new Map(),
    counts = new Map(),
    manual = new Set(),
    dependencies = new Set()
  const warnings = omitted.map((file) => file + ' はサイズ上限のため未検査です')
  let wildcard = false
  for (const [file, text] of Object.entries(files)) {
    if (/\.bib$/i.test(file)) {
      const parsed = parseBib(text, file)
      entries.push(...parsed.entries)
      warnings.push(...parsed.warnings)
    } else if (/\.tex$/i.test(file))
      citations(
        text,
        file,
        (key, ref) => {
          if (ref.name === 'bibitem') {
            manual.add(key)
            return
          }
          if (ref.name === 'nocite' && key === '*') {
            wildcard = true
            return
          }
          if (!refs.has(key)) refs.set(key, [])
          refs.get(key).push(ref)
        },
        warnings,
      )
  }
  for (const entry of entries) {
    counts.set(entry.key, (counts.get(entry.key) || 0) + 1)
    for (const name of ['crossref', 'xref', 'xdata', 'related', 'entryset']) {
      for (const key of entry[name]?.split(',') || []) dependencies.add(key.trim())
    }
  }
  for (const entry of entries) {
    entry.uses = refs.get(entry.key) || []
    entry.duplicate = counts.get(entry.key) > 1 || manual.has(entry.key)
    entry.reason = entry.uses.length
      ? '引用 ' + entry.uses.length + ' 件'
      : dependencies.has(entry.key)
        ? '他の文献から参照'
        : wildcard
          ? '全件出力'
          : warnings.length
            ? '要確認'
            : '未使用候補'
    entry.unused = entry.reason === '未使用候補'
  }
  const missing = []
  for (const [key, uses] of refs)
    if (!counts.has(key) && !manual.has(key))
      missing.push({ key, uses, missing: true, reason: 'キー未登録' })
  return { entries, missing, warnings, wildcard }
}

export function replaceEntry(files, file, original, raw) {
  const current = files[file] || ''
  if (original && !raw.trim()) {
    if (!original.unused || original.duplicate) throw Error('削除できるのは重複のない未使用候補のみです')
    return current.slice(0, original.begin) + current.slice(original.end)
  }
  const { entries, warnings } = parseBib(raw, file)
  const entry = entries[0]
  if (
    entries.length !== 1 ||
    warnings.length ||
    raw.slice(0, entry.begin).trim() ||
    raw.slice(entry.end).trim()
  )
    throw Error('BibTeX の文献を 1 件入力してください')
  if (original && original.key !== entry.key && !original.unused && !original.duplicate)
    throw Error('引用中のキーは変更できません')
  if (original?.key !== entry.key && analyze(files).entries.some((e) => e.key === entry.key))
    throw Error('同じ文献キーがすでにあります')
  if (original) return current.slice(0, original.begin) + raw.trim() + current.slice(original.end)
  return current + (current ? '\n\n' : '') + raw.trim() + '\n'
}
