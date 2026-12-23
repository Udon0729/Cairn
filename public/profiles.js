import { criteria, stages, scope, scopeKey, label, describe } from './criteria.js'
import { $, date, api as call, el, id as project } from './source.js'
const back = /^[a-f0-9]{24}$/.test(project) ? './?detail=' + project + '&preflight=1' : './'
const main = $('#content')
$('#back').href = back
const stamp = (value) => date(value, true)
const ref = (p) => ({ id: p.id, rev: p.rev })
let profiles = []
function reset(title) {
  main.replaceChildren()
  window.scrollTo(0, 0)
  if (title) el(main, 'h2', title)
}
async function run(button, fn) {
  if (button?.disabled) return
  if (button) button.disabled = true
  $('#notice').textContent = ''
  try {
    await fn()
  } catch (e) {
    $('#notice').textContent = e.message
    window.scrollTo(0, 0)
  } finally {
    if (button) button.disabled = false
  }
}
function button(root, text, fn, cls) {
  const b = el(root, 'button', text, cls)
  b.type = 'button'
  b.onclick = () => run(b, fn)
  return b
}
const api = (op, data) => call('/profiles', op ? { op, ...data } : undefined)
function badge(root, p) {
  const count = p.rules.filter((r) => r.confirmedAt).length
  el(
    root,
    'span',
    p.archived ? '保管済み' : count + ' / ' + p.rules.length + ' 条件を確認',
    'badge ' + (count === p.rules.length ? 'ok' : 'warn'),
  )
}
function changes(parent, oldRules, newRules) {
  const same = (a, b) => ['kind', 'value', 'url', 'section', 'quote', 'note'].every((k) => a[k] === b[k])
  const removed = oldRules.filter((a) => !newRules.some((b) => same(a, b)))
  const added = newRules.filter((a) => !oldRules.some((b) => same(a, b)))
  if (!removed.length && !added.length) {
    el(parent, 'p', '条件と根拠は前版と同じです。', 'muted')
    return
  }
  const box = el(parent, 'details')
  el(box, 'summary', '前版との差分　旧 ' + removed.length + ' 件 / 新 ' + added.length + ' 件')
  for (const [name, rows] of [
    ['旧', removed],
    ['新', added],
  ])
    for (const rule of rows) {
      const card = el(box, 'article')
      el(card, 'b', name + '　' + describe(rule))
      evidence(card, rule)
    }
}
function use(root, p) {
  if (back === './' || p.archived) return
  el(root, 'a', 'この版を選んで投稿前チェック', 'btn').href = back + '&profile=' + p.id + '&rev=' + p.rev
}
async function list() {
  const [all, inbox] = await Promise.all([api(), api('inbox')])
  profiles = all
  reset('投稿規定プロファイル')
  el(
    main,
    'p',
    '投稿先・年度・投稿区分・投稿段階ごとに管理します。Agent の案は未確認のまま届きます。規定の原文を確認した条件だけが検査に使われます。',
    'note',
  )
  const prompt = el(main, 'details')
  el(prompt, 'summary', 'Agent に公式規定を調べてもらう')
  el(
    prompt,
    'p',
    '公式の投稿規定 URL と年度・区分・段階を指定し、cairn_profile_draft に規定案を送るよう依頼してください。改訂を調べる場合も同じ区分を指定します。結果はこの画面を再読み込みすると表示されます。',
  )
  for (const s of inbox) {
    const card = el(main, 'article')
    el(card, 'span', 'Agent 案 · 未確認', 'badge warn')
    el(card, 'h3', scope(s))
    el(card, 'small', stamp(s.date) + ' · ' + s.rules.length + ' 条件')
    const row = el(card, 'div', '', 'actions')
    const current = profiles.find((p) => scopeKey(p) === scopeKey(s))
    if (current) changes(card, current.rules, s.rules)
    button(row, '案を確認', () => editor(s, current, s.id))
    button(row, '却下', async () => {
      await api('dismiss', { ref: ref(s) })
      await list()
    })
  }
  if (!all.length) el(main, 'p', 'まだ登録されていません。新規作成から規定を登録できます。', 'muted')
  const archive = document.createElement('details')
  el(archive, 'summary', '保管済み')
  for (const p of all) {
    const card = el(p.archived ? archive : main, 'article')
    badge(card, p)
    el(card, 'h3', label(p))
    el(card, 'small', stamp(p.date) + ' 更新')
    const row = el(card, 'div', '', 'actions')
    button(row, '条件・履歴を確認', () => detail(p.id))
    use(row, p)
  }
  if (archive.children.length > 1) main.append(archive)
}
function evidence(card, r) {
  if (r.url) {
    const a = el(card, 'a', r.url + ' ↗')
    a.href = r.url
    a.rel = 'noopener noreferrer'
    a.target = '_blank'
  }
  if (r.section) el(card, 'p', r.section, 'muted')
  if (r.quote) el(card, 'blockquote', r.quote)
  if (r.note) el(card, 'p', r.note)
}
async function detail(id, rev) {
  const history = await api('history', { ref: { id } })
  const current = history[0],
    p = history.find((o) => o.rev === rev) || current
  const live = p.rev === current.rev
  reset(label(p))
  const menu = el(main, 'select')
  menu.id = 'versions'
  menu.setAttribute('aria-label', '規定の版')
  for (const v of history) {
    const mode = { draft: 'ドラフト', confirm: '条件確認', archive: '保管', restore: '再開' }[v.op]
    menu.add(new Option('v' + v.rev + ' · ' + mode + ' · ' + stamp(v.date), v.rev))
  }
  menu.value = p.rev
  const prior = history.find((o) => o.rev === p.rev - 1)
  if (prior && p.op === 'draft') changes(main, prior.rules, p.rules)
  menu.onchange = () => run(menu, () => detail(id, Number(menu.value)))
  const top = el(main, 'div', '', 'actions')
  button(top, '一覧に戻る', list)
  if (live && !p.archived) {
    button(top, '条件を改訂', () => editor(p, p))
    use(top, p)
  }
  button(top, '別の年度・区分にコピー', () =>
    editor({ ...p, stage: '', rules: p.rules.map((r) => ({ kind: r.kind, value: r.value })) }),
  )
  if (!live) el(main, 'p', '過去の版です。この版で新しい検査は実行できません。', 'note')
  else if (!p.archived)
    el(
      main,
      'p',
      '各 URL の公式文書を開き、対象年度・区分・投稿段階、原文と数値・単位が一致する条件だけにチェックしてください。',
      'note',
    )
  const boxes = []
  for (const [i, r] of p.rules.entries()) {
    const card = el(main, 'article')
    el(
      card,
      'span',
      r.confirmedAt ? '根拠確認済み' : '未確認',
      'badge ' + (r.confirmedAt ? 'ok' : 'unknown'),
    )
    el(card, 'b', describe(r))
    el(
      card,
      'p',
      criteria[r.kind].mode === 'auto'
        ? '自動判定'
        : criteria[r.kind].mode === 'assist'
          ? '候補検出・目視確認'
          : '目視確認',
      'muted',
    )
    evidence(card, r)
    if (r.confirmedAt) el(card, 'small', stamp(r.confirmedAt) + ' · ' + r.confirmedBy)
    else if (!r.url || !r.section || !r.quote)
      el(card, 'p', '公式 URL・該当箇所・原文を揃えてください。', 'error')
    else if (live && !p.archived) {
      const l = el(card, 'label', '', 'check')
      const box = el(l, 'input')
      box.type = 'checkbox'
      box.value = i
      l.append('公式文書と条件の一致を確認しました')
      boxes.push(box)
    }
  }
  const bottom = el(main, 'div', '', 'actions')
  if (boxes.length)
    button(
      bottom,
      '選択した条件を確認済みにする',
      async () => {
        const indices = boxes.filter((b) => b.checked).map((b) => Number(b.value))
        await api('confirm', { ref: ref(p), indices })
        await detail(p.id)
      },
      'primary',
    )
  if (live)
    button(bottom, p.archived ? '未確認で再開' : '保管する', async () => {
      if (!p.archived && !confirm('この規定を保管し、新しいチェックへの適用を停止しますか？')) return
      await api(p.archived ? 'restore' : 'archive', { ref: ref(p) })
      await list()
    })
}
function addRule(r = {}) {
  const box = $('#rule').content.firstElementChild.cloneNode(true)
  const kind = box.elements.kind
  for (const [key, def] of Object.entries(criteria)) kind.add(new Option(def.name, key))
  function change(value = '') {
    const d = criteria[kind.value],
      wrapper = box.querySelector('.value')
    wrapper.replaceChildren(d?.unit ? '条件（' + d.unit + '）' : '条件')
    const field = el(wrapper, d?.choices ? 'select' : 'input')
    field.name = 'value'
    field.required = true
    if (d?.choices) {
      field.add(new Option('選んでください', ''))
      for (const [key, label] of Object.entries(d.choices)) field.add(new Option(label, key))
    } else {
      field.maxLength = 500
      if (d?.unit) field.inputMode = 'decimal'
    }
    field.value = value
  }
  kind.value = r.kind || ''
  kind.onchange = () => change()
  change(r.value)
  for (const key of ['url', 'section', 'quote', 'note']) box.elements[key].value = r[key] || ''
  box.querySelector('.remove').onclick = () => box.remove()
  box.querySelector('.copySource').onclick = () => {
    box.elements.url.value = box.previousElementSibling.elements.url.value
  }
  $('#conditions').append(box)
}
function editor(p = {}, previous, suggestion) {
  reset(suggestion ? 'Agent 案を確認' : previous ? '規定を改訂' : 'プロファイルを作成')
  button(main, '一覧に戻る', list)
  if (previous) {
    el(main, 'p', label(previous) + ' の次の版として保存します。旧版は履歴に残ります。', 'note')
    if (suggestion) {
      const old = el(main, 'details')
      el(old, 'summary', '現在の規定と照合')
      for (const rule of previous.rules) {
        const a = el(old, 'article')
        el(a, 'b', describe(rule))
        evidence(a, rule)
      }
    }
  }
  main.append($('#editor').content.cloneNode(true))
  const form = $('#draft')
  for (const [key, title] of Object.entries(stages)) form.elements.stage.add(new Option(title, key))
  for (const k of ['venue', 'year', 'track', 'stage']) {
    form.elements[k].value = p[k] || ''
    form.elements[k].disabled = !!previous || !!suggestion
  }
  for (const r of p.rules || [{}]) addRule(r)
  $('#addRule').onclick = () => addRule()
  form.onsubmit = (e) => {
    e.preventDefault()
    run(e.submitter, async () => {
      const data = {
        suggestion,
        rules: [...form.querySelectorAll('fieldset')].map((box) =>
          Object.fromEntries([...box.elements].filter((e) => e.name).map((e) => [e.name, e.value])),
        ),
      }
      for (const k of ['venue', 'year', 'track', 'stage']) data[k] = form.elements[k].value
      data.year = Number(data.year)
      if (previous && !confirm('新しい版の全条件を未確認に戻します。保存しますか？')) return
      const saved = await api('draft', { ref: previous ? ref(previous) : null, data })
      await detail(saved.id)
    })
  }
}
$('#new').onclick = () => editor()
run(null, list)
