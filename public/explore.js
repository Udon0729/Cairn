import { $, figure, api, esc, icon, date, params, initialData, navigation } from './source.js'

navigation('explore')
const call = (op, data = {}) => api('/explore', { op, ...data })
const types = {
  method: '手法',
  tool: 'ツール・実装',
  data: 'データ',
  metric: '指標',
  observation: '観察',
  question: '目的',
}
const labels = {
  title: '名前',
  origin: '背景・出典',
  input: '入力データ・前提条件',
  capability: '機能・測定対象',
  limits: '制約・副作用',
  value: '期待する成果と用途',
  need: '必要な機能・データ',
  prior: '先行研究・既存手法の到達点と出典',
  advantage: '組み合わせによる新たな判断基準',
  baseline: '比較手法（既存要素を使用しない場合）',
  tradeoff: '転用の根拠と追加コスト',
  hypothesis: '仮説',
  prediction: '仮説から予測される差',
  rival: '競合仮説',
  counter: '競合仮説から予測される差',
  test: '仮説を判別する最小限の実験',
  negative: 'どちらの仮説も支持されない場合の解釈',
  assessment: '結果と各予測の一致・不一致',
  uncertainty: '未検証の説明・限界',
  reason: '判断の根拠（自分のみ）',
}
const outcome = {
  hypothesis: '仮説を支持',
  rival: '競合仮説を支持',
  neither: 'どちらも支持しない',
  unclear: '判別できない',
}
const sourceKinds = { topic: 'テーマ', ref: '文献', paper: '原稿', study: '実験', claim: '主張' }
const categories = { parts: '要素', questions: '目的', plans: '検証案' }
const comparison =
  'prior advantage baseline tradeoff hypothesis prediction rival counter test negative'
const dialog = $('dialog'),
  detail = $('#detail'),
  filter = $('#filter')
let board,
  catalog = [],
  loadingSources,
  loadVersion = 0,
  active,
  tab = 'parts',
  version = 0
const sourceKey =
  params.get('source') || (params.get('study') ? 'study:' + params.get('study') : '')
let bySource = new Map(),
  nodes = new Map(),
  plans = new Map(),
  searchText = new Map()
const source = (k) => bySource.get(k)
const item = (id) => nodes.get(id)
const plan = (id) => plans.get(id)
const title = (id) => esc(item(id)?.title || '利用不可')
const parts = () => board.items.filter((i) => i.kind !== 'question' && !i.archived)
const questions = () => board.items.filter((i) => i.kind === 'question' && !i.archived)
const fields = (keys) => keys.split(' ')
const tags = (xs) => xs.map((t) => `<span class="tag">${esc(t)}</span>`).join('')
const facts = (v, keys) =>
  `<dl>${fields(keys)
    .map((k) => `<div><dt>${labels[k]}</dt><dd>${esc(v[k])}</dd></div>`)
    .join('')}</dl>`
const labAuthor = (v) => v.author && !['local', 'web'].includes(v.author)
const author = (v) => labAuthor(v) ? esc(v.author) : (v.author === 'local' ? 'エージェント' : '自分')
const findings = new Map()
const related = (p) => findings.get(p.id) || []
const state = (p) => {
  if (p.state === 'returned') return '差し戻し'
  if (p.state === 'pending') return p.changed ? '要再検討' : '実験未割当'
  if (p.unread) return '結果を解釈'
  return p.finding ? '観察を登録済み' : '検証中'
}
const pending = (p) => p.unread
const goto = (id, label) =>
  `<button class="jump" data-go="${id}">${label}${icon('arrow-right')}</button>`
const showError = (e) => {
  const el = $(dialog.open ? '#error' : '#notice')
  el.textContent = e.message
  el.scrollIntoView({ block: 'nearest' })
}
const open = (heading, html, submit, save) => {
  dialog.innerHTML = `<div class="heading2"><h2 id="title">${heading}</h2><button class="icon" aria-label="閉じる" data-act="close">${icon('x')}</button></div>${submit ? `<form>${html}<p id="error" role="alert"></p><div class="actions"><button class="primary">${submit}</button><button type="button" data-act="close">キャンセル</button></div></form>` : html + '<p id="error" role="alert"></p>'}`
  if (submit)
    $('dialog form').onsubmit = async (e) => {
      e.preventDefault()
      const button = e.submitter || $('dialog .primary')
      button.disabled = true
      try {
        const data = new FormData(e.target)
        const id = await save(Object.fromEntries(data), data)
        filter.value = ''
        dialog.close()
        await load(id)
      } catch (e) {
        showError(e)
      } finally {
        button.disabled = false
      }
    }
  if (!dialog.open) dialog.showModal()
  dialog.scrollTop = 0
}
const input = (key, label = labels[key], value = '', placeholder = '', max = 2400) =>
  `<label>${label}${max === 2400 ? `<textarea rows="2" name="${key}" maxlength="2400" required placeholder="${esc(placeholder)}">${esc(value)}</textarea>` : `<input name="${key}" value="${esc(value)}" required maxlength="${max}" placeholder="${esc(placeholder)}">`}</label>`
const inputs = (keys, v = {}) =>
  fields(keys)
    .map((k) => input(k, labels[k], v[k]))
    .join('')
const checkbox = (name, label, checked = false, value = 'true') =>
  `<label class="check"><input type="checkbox" name="${name}" value="${esc(value)}" ${checked ? 'checked' : ''}>${esc(label)}</label>`
const select = (name, label, options, selected = '', required = true) =>
  `<label>${label}<select name="${name}" ${required ? 'required' : ''}>${options.map(([k, v]) => `<option value="${esc(k)}" ${k === selected ? 'selected' : ''}>${esc(v)}</option>`).join('')}</select></label>`
const tagInput = (v, q = false) =>
  input(
    'tags',
    (q ? '必要な機能のタグ' : '機能のタグ') + '（カンマ区切り）',
    v.tags?.join(', '),
    '例　時刻推定, 誤差の局所化',
    1200,
  )
const parseTags = (v) =>
  v
    .split(/[,、，]/)
    .map((t) => t.trim())
    .filter(Boolean)
const ref = (v) => ({ id: v.id, rev: v.rev })
const labelSource = (s) => sourceKinds[s.key.split(':')[0]] + ' · ' + s.title
function linkSource(k) {
  const [kind, id] = k.split(':'),
    s = source(k)
  if (!s) return '<small>参照先を利用できません</small>'
  const url = {
    paper: './?detail=' + id,
    ref: 'library.html?paper=' + id,
    study: 'experiments.html?study=' + id,
    topic: 'projects.html?tab=topics#topic-' + id,
    claim: 'projects.html?tab=evidence&project=' + s.project + '#claim-' + id,
  }
  return `<a href="${esc(url[kind])}">${esc(labelSource(s))} ↗</a>`
}
const runKey = (r) => r.study + '/' + r.run + '@' + r.rev
async function edit(kind, v = {}, seedRun) {
  const load = loadVersion
  await loadSources()
  if (load !== loadVersion || dialog.open) return
  const selected = v.evidence || (seedRun ? [seedRun] : [])
  const evidence = [
    ...selected,
    ...board.inbox.filter((r) => !selected.some((s) => runKey(s) === runKey(r))),
  ]
  const runs = evidence.length
    ? `<details ${selected.length ? 'open' : ''}><summary>根拠とする実験記録とバージョンを選択</summary><div class="choices">${evidence.map((r) => checkbox('evidence', runKey(r) + ' · ' + { completed: '完了', failed: '失敗', cancelled: '中止' }[r.state], selected.includes(r), runKey(r))).join('')}</div></details>`
    : ''

  const q = kind === 'question',
    links =
      v.sources || (seedRun ? ['study:' + seedRun.study] : source(sourceKey) ? [sourceKey] : [])
  const kindSelect =
    !q && !v.id
      ? select(
          'kind',
          '種類',
          Object.entries(types).filter(([k]) => k !== 'question'),
          kind,
        )
      : ''
  const titleField = input(
    'title',
    q ? '目的' : '要素名',
    v.title,
    q ? '例　字幕と音声の同期誤差を測定する' : '例　音声同期ツール',
    300,
  )
  const access =
    checkbox('shared', v.labStudy ? '本文をローカル MCP と実験の共有先（研究室）に共有する' : '本文をローカル MCP に共有する（関連資料のリンクは非公開）', v.shared) +
    (v.id ? checkbox('archived', 'アーカイブして候補から除外', v.archived) : '')
  const body = v.finding
    ? ''
    : kindSelect +
      titleField +
      input(
        'origin',
        labels.origin,
        v.origin ??
          (seedRun
            ? runKey(seedRun) + ' ' + (seedRun.summary || '')
            : source(sourceKey)
              ? labelSource(source(sourceKey))
              : ''),
        q ? '例　長時間収録の予備実験' : '元の用途・論文・リポジトリ・コードのバージョン',
      ) +
      inputs(q ? 'value need' : 'input capability limits', v) +
      tagInput(v, q) +
      runs +
      `<details ${links.length ? 'open' : ''}><summary>関連資料・実験をリンク</summary><div class="choices">${catalog.map((s) => checkbox('sources', labelSource(s), links.includes(s.key), s.key)).join('') || '資料なし'}</div></details>`
  open(
    v.finding ? '観察の共有設定' : (q ? '目的' : '要素') + (v.id ? 'を編集' : 'を追加'),
    body + access,
    '保存',
    async (x, data) => {
      const base = { ...ref(v), shared: !!x.shared, archived: !!x.archived }
      if (v.finding) return (await call('access', base)).id
      if (v.labStudy) base.labStudy = v.labStudy
      const sources = data.getAll('sources').concat(links.filter((k) => !source(k)))
      const pinned = evidence
        .filter((r) => data.getAll('evidence').includes(runKey(r)))
        .map(({ study, run, rev }) => ({ study, run, rev }))
      return (
        await call('save', {
          kind,
          ...x,
          ...base,
          tags: parseTags(x.tags),
          sources,
          evidence: pinned,
        })
      ).id
    },
  )
}

// Render only the visible batch. All records remain available to the search.
function batches(container, rows, size, render) {
  let start = 0
  function more() {
    const label = container.querySelector('[data-more]')
    const stop = Math.min(rows.length, start + size)
    const html = rows.slice(start, stop).map(render).join('')
    if (label) label.insertAdjacentHTML('beforebegin', html)
    else container.insertAdjacentHTML('beforeend', html)
    start = stop
    if (start === rows.length) {
      label?.remove()
      return
    }
    const button = label || document.createElement('button')
    button.dataset.more = ''
    button.textContent = 'さらに表示　残り ' + (rows.length - start) + ' 件'
    button.onclick = more
    if (!label) container.append(button)
  }
  more()
}

function list() {
  if (!board) return
  const list =
    tab === 'plans'
      ? board.plans
      : board.items.filter((v) => (v.kind === 'question') === (tab === 'questions'))
  const text = filter.value.trim().toLowerCase()
  $('.tabs').innerHTML = Object.entries(categories)
    .map(
      ([k, name]) =>
        `<button data-tab="${k}" aria-pressed="${k === tab}">${name}${k === 'plans' && board.plans.some(pending) ? `<b>${board.plans.filter(pending).length}</b>` : ''}</button>`,
    )
    .join('')

  const container = $('#results')
  const matches = text
    ? list.filter((v) => {
        if (!searchText.has(v.id))
          searchText.set(
            v.id,
            JSON.stringify([v, item(v.question), ...(v.sources || []).map(source)]).toLowerCase(),
          )
        return searchText.get(v.id).includes(text)
      })
    : list
  container.replaceChildren()
  container.scrollTop = 0
  if (!matches.length)
    container.innerHTML = `<p class="hint">${text ? '一致する記録はありません' : categories[tab] + 'は未登録です'}</p>`
  else
    batches(container, matches, 48, (v) => {
      const p = !!v.parts
      const label = p
        ? state(v)
        : types[v.kind] +
          (v.finding ? ' · 実験由来' : '') +
          (v.archived ? ' · 保管' : v.shared ? ' · 共有' : '')
      return `<button class="indexEntry" data-go="${v.id}" aria-pressed="${active === v.id}"><span class="${p && pending(v) ? 'alert' : ''}">${label}</span><strong>${p ? title(v.question) : esc(v.title)}</strong><small>${p ? esc(v.hypothesis) : esc(v.tags.join(' · '))}</small></button>`
    })
}
function intro() {
  return `<div class="intro">${figure('explore')}
 <h2>研究成果の転用先を探索</h2><p>手法やデータを要素として登録し、目的ごとに利用可能な要素を比較します。</p>
 <div class="actions"><button data-new="method" class="primary">${icon('shapes')}要素を登録</button><button data-new="question">${icon('compass')}目的を登録</button></div></div>`
}
function uses(v) {
  return board.plans
    .flatMap((p) =>
      p.parts
        .filter((c) => [c.id, c.other, p.question].includes(v.id))
        .map((c) => {
          const f = related(p).find((f) => f.id === p.finding)
          return `<article><small>${state(p)} · ${title(c.id)}</small><p>${title(p.question)}　${esc(c.role)}</p><h3>転用先　${title(c.other)}</h3><p>${esc(c.transfer)}</p><p>制約　${esc(c.obstacle)}</p>
 ${f ? `<p>得た知見　${esc(f.reuse[c.id].learned)}</p><p>次の検証　${esc(f.reuse[c.id].next)}</p>` : ''}
 <div class="actions">${goto(p.id, '検証案へ')}${goto(c.other, '転用先を開く')}</div></article>`
        }),
    )
    .join('')
}
// Browse the already loaded snapshot. A fresh server brief is required for writing.
function candidates(v) {
  const q = v.kind === 'question'
  const rows = (q ? parts() : questions()).map((i) => {
    const [needs, offers] = q ? [v.tags, i.tags] : [i.tags, v.tags]
    const common = [],
      missing = []
    for (const t of needs) (offers.includes(t) ? common : missing).push(t)
    const complements = Object.fromEntries(
      missing.filter((t) => Object.hasOwn(board.providers, t)).map((t) => [t, board.providers[t]]),
    )
    return { item: i, common, missing, complements }
  })
  return rows.sort((a, b) => b.common.length - a.common.length)
}
function itemDetail(v) {
  const q = v.kind === 'question',
    rows = v.archived ? [] : candidates(v),
    history = uses(v),
    from = board.findings.find((f) => f.id === v.finding)
  detail.innerHTML = `<div class="eyebrow">${types[v.kind]} · ${author(v)} · v${v.rev} · ${v.archived ? '保管中' : v.shared ? 'MCP 共有' : '非公開'}<button data-act="history" class="icon" aria-label="変更履歴">${icon('history')}</button><button data-act="edit">${v.finding ? '共有設定' : '編集'}</button></div>
 <h2>${esc(v.title)}</h2><div class="chips">${tags(v.tags)}</div>
 ${facts(v, q ? 'value need origin' : 'capability input limits origin')}<div class="links">${(v.sources || []).map(linkSource).join('')}${(v.evidence || []).map((r) => runLink(r, r.run, r.rev)).join('')}${from ? goto(from.plan, '検証結果を確認') : ''}</div>
 ${
   v.archived
     ? ''
     : `<section class="matches"> <div class="actions">${questions().length >= 2 && parts().length ? `<button data-act="compose" class="primary">${icon('git-fork')}検証案を作成</button>` : '<p>転用先を比較するには、要素を1件以上、目的を2件以上登録してください。</p>'}
 ${!parts().length ? '<button data-new="method">要素を追加</button>' : ''}<button data-new="question">別の目的を追加</button></div><h3>${q ? '利用可能な要素' : '転用先の候補'}<small>${rows.length} 件</small></h3>
</section>`
 }
 ${history ? `<section><h3>用途と検証の履歴</h3>${history}</section>` : ''}`
  if (rows.length)
    batches(
      $('#detail .matches'),
      rows,
      12,
      ({ item: i, common, missing, complements }) => `<article>${goto(i.id, esc(i.title))}
 <p>${esc(q ? i.capability : i.need)}</p><small>${esc(q ? i.limits : i.value)}</small><div class="chips">${tags(common) || '<small>共通タグなし</small>'}${missing.length ? `<small>不足　${esc(missing.join('・'))}</small>` : ''}</div>${Object.entries(
   complements,
 )
   .map(
     ([tag, ids]) =>
       `<div class="links"><small>${esc(tag)}を補える要素</small>${ids.map((id) => goto(id, title(id))).join('')}</div>`,
   )
   .join('')}</article>`,
    )
}

function studySelector(brief, optional) {
  return select(
    'study',
    '対応する実験',
    [
      ['', optional ? '後で実験を割り当てる' : '実験を選択'],
      ...brief.studies.map((s) => [
        s.study,
        [s.study, s.question, s.dataset, s.metric].join(' · '),
      ]),
    ],
    params.get('study'),
    !optional,
  )
}
function target(brief, study) {
  if (!study) return {}
  return { study, studyRev: brief.studies.find((s) => s.study === study).rev }
}
async function compose(v) {
  const b = await call('brief', { seed: v.id, revision: board.revision })
  if (active !== v.id || dialog.open) return
  const q = v.kind === 'question'
  const matches = candidates(v).map((m) => m.item)
  const qs = q ? questions() : matches
  const assets = q ? matches : parts().sort((a, c) => Number(c.id === v.id) - Number(a.id === v.id))
  const initial = q ? v.id : qs[0].id
  const options = qs.map((i) => [i.id, i.title])
  const roleFields = (
    i,
  ) => `${input('role' + i, 'この検証での役割')}${select('other' + i, '転用先（この要素を単独で使用）', options)}
 ${input('transfer' + i, '転用方法')}${input('obstacle' + i, '転用時の制約')}`
  const choices = assets
    .map(
      (a, i) =>
        `<div class="part">${checkbox('part', a.title, i === 0, a.id)}<small>${esc(a.capability)} · ${esc(a.limits)}</small><fieldset hidden disabled></fieldset></div>`,
    )
    .join('')
  open(
    '検証案を作成',
    select('question', '検証の目的', options, initial) +
      studySelector(b, true) +
      '<p id="needs"></p><h3>要素ごとの役割と転用先</h3>' +
      choices +
      '<h3>既存手法との比較</h3>' +
      inputs('prior advantage baseline tradeoff') +
      '<h3>仮説と予測</h3>' +
      inputs('hypothesis prediction rival counter test negative') +
      '<small>実験を選択すると保存時に実行計画を作成できます。この画面で作成した検証案は初期状態では非公開です。</small>',
    '検証案を保存',
    async (x, data) => {
      const chosen = new Set(data.getAll('part'))
      const selected = assets.flatMap((a, i) =>
        chosen.has(a.id)
          ? [
              {
                id: a.id,
                role: x['role' + i],
                other: x['other' + i],
                transfer: x['transfer' + i],
                obstacle: x['obstacle' + i],
              },
            ]
          : [],
      )
      return (
        await call('propose', {
          seed: v.id,
          token: b.token,
          question: x.question,
          parts: selected,
          ...target(b, x.study),
          ...Object.fromEntries(fields(comparison).map((k) => [k, x[k]])),
        })
      ).id
    },
  )
  const question = $('[name=question]')
  if (q) question.querySelectorAll('option').forEach((o) => (o.disabled = o.value !== initial))
  else $('[name=part]').onclick = (e) => e.preventDefault()
  function update() {
    const current = item(question.value),
      covered = new Set()
    document.querySelectorAll('.part').forEach((part, i) => {
      const checked = part.querySelector('input').checked
      const group = part.querySelector('fieldset')
      group.disabled = !checked
      group.hidden = !checked
      if (!checked) return
      if (!group.childElementCount) group.innerHTML = roleFields(i)
      const other = part.querySelector('select')
      for (const o of other.options) o.disabled = o.value === current.id
      if (other.value === current.id) other.value = qs.find((v) => v.id !== current.id).id
      assets[i].tags.forEach((t) => covered.add(t))
    })
    $('#needs').textContent =
      current.value +
      '　' +
      current.need +
      '　不足する機能　' +
      (current.tags.filter((t) => !covered.has(t)).join('・') || 'なし')
  }
  $('dialog form').onchange = update
  update()
}

const runLink = (p, run, rev) =>
  `<a href="experiments.html?study=${p.study}&run=${run}&revision=${rev}">${esc(p.study)}/${esc(run)} · v${rev} ↗</a>`
function finding(p, f, original) {
  const v = f.observation
  return `<article><small>${author(f)} · ${date(f.updated)} · ${{ pending: '以前のドラフト', recorded: '観察として登録', approved: '確認済み', returned: '差し戻し' }[f.state]}</small>
 <h3>${outcome[f.outcome]}　${esc(v.title)}</h3><div class="links">${Object.entries(f.runs)
   .map(([k, rev]) => runLink(p, k, rev))
   .join('')}</div>
 ${facts(f, 'assessment uncertainty')}${facts(v, 'input capability limits')}${tags(v.tags)}
 ${p.parts.map((c) => `<h3>${esc(original(c.id).title)} → ${esc(original(c.other).title)}</h3><p>${esc(f.reuse[c.id].learned)}</p><p>次の検証　${esc(f.reuse[c.id].next)}</p>`).join('')}
 ${f.reason ? `<p>判断の根拠　${esc(f.reason)}</p>` : ''}
 ${f.concept ? goto(f.concept, '観察から探索する') : ''}</article>`
}
async function planDetail(p, seq) {
  const ctx = p.study ? await call('inspect', { plan: p.id }) : null
  const originals = ctx?.originals || (p.changed ? await call('originals', { id: p.id }) : [])
  if (seq !== version) return
  const original = (id) => originals.find((i) => i.id === id) || item(id)
  const describe = (id) => {
    const i = original(id)
    return `<details><summary>${esc(i.title)} · v${p.pins[id]}</summary>${facts(i, i.kind === 'question' ? 'origin need value' : 'origin capability input limits')}${goto(id, '現在の記録')}</details>`
  }
  detail.innerHTML = `<div class="eyebrow">${state(p)} · ${author(p)} · ${date(p.updated)}<button data-act="share">${p.shared ? '共有設定' : '非公開'}</button></div><h2>${esc(original(p.question).title)}</h2>
 ${p.changed ? '<p class="alert">元の記録に更新があります。' + (ctx ? '実験を割り当てた時点の版を表示中です。' : '最新の記録から再検討してください。') + '</p>' : ''}
 ${describe(p.question)}${facts(p, 'prior advantage baseline tradeoff')}
 <section><h3>要素の役割と転用先</h3>${p.parts.map((c) => `<article>${describe(c.id)}<p>役割　${esc(c.role)}</p>${describe(c.other)}<p>転用　${esc(c.transfer)}</p><p>制約　${esc(c.obstacle)}</p></article>`).join('')}</section>
 <section><h3>仮説と予測</h3>${facts(p, 'hypothesis rival prediction counter test negative')}</section>
 ${p.reason ? `<p>判断の根拠　${esc(p.reason)}</p>` : ''}
 <div class="actions">${p.state === 'pending' && !p.changed ? '<button class="primary" data-act="bind">実験を割り当てる</button>' : ''}${goto(p.seed, '起点に戻る')}</div>
 ${
   ctx
     ? `<section><h3>実験ノート　<a href="experiments.html?study=${p.study}">${p.study} ↗</a></h3>
 ${ctx.rows.map((r) => `<p>${runLink(p, r.run, r.rev)}　${{ completed: '完了', failed: '失敗', cancelled: '中止' }[r.state]}　${esc(r.variant)}　${r.score ?? ''}<br>${esc(r.summary)}</p>`).join('') || '<p>まだ結果がありません。</p>'}
 ${ctx.unread ? '<button class="primary" data-act="interpret">結果を解釈する</button>' : ''}
 ${related(p)
   .map((f) => finding(p, f, original))
   .join('')}</section>`
     : ''
 }`
  if ($('[data-act=interpret]'))
    $('[data-act=interpret]').onclick = () => interpret(p, ctx, original)
}

function interpret(p, ctx, original) {
  const draft = related(p).find(
    (f) =>
      f.state === 'pending' &&
      Object.keys(f.runs).length === ctx.rows.length &&
      ctx.rows.every((r) => f.runs[r.run] === r.rev),
  )
  const targets = p.parts
    .map(
      (c, i) =>
        `<h3>${esc(original(c.id).title)} → ${esc(original(c.other).title)}</h3><p>${esc(c.transfer)}　${esc(c.obstacle)}</p>${input('learned' + i, 'この要素に関する知見', draft?.reuse[c.id].learned)}${input('next' + i, '転用先での検証方法', draft?.reuse[c.id].next)}`,
    )
    .join('')
  open(
    '結果を解釈する',
    facts(p, 'prediction counter') +
      ctx.rows
        .map((r) => `<p>${runLink(p, r.run, r.rev)}　${esc(r.summary)}　${r.score ?? ''}</p>`)
        .join('') +
      select('outcome', '予測との関係', Object.entries(outcome), draft?.outcome || 'unclear') +
      inputs('assessment uncertainty', draft) +
      '<h3>再利用できる観察</h3>' +
      input('title', '観察の名前', draft?.observation.title, '', 300) +
      inputs('input capability limits', draft?.observation) +
      tagInput(draft?.observation || {}) +
      targets,
    '観察を登録',
    async (x) => {
      const reuse = Object.fromEntries(
        p.parts.map((c, i) => [c.id, { learned: x['learned' + i], next: x['next' + i] }]),
      )
      const { title, outcome, assessment, uncertainty, input, capability, limits } = x
      const result = await call('interpret', {
        plan: p.id,
        token: ctx.token,
        reuse,
        title,
        outcome,
        assessment,
        uncertainty,
        input,
        capability,
        limits,
        tags: parseTags(x.tags),
      })
      return result.concept
    },
  )
}

async function bind(p) {
  const b = await call('brief', { seed: p.seed, revision: board.revision })
  if (active !== p.id || dialog.open) return
  const create = '<a href="experiments.html" target="_blank" rel="noopener">実験ノートを開く ↗</a>'
  if (!b.studies.length) {
    open(
      '実験を割り当てる',
      '<p>未割当の実験がありません。実験を作成してから、もう一度「実験を割り当てる」を開いてください。</p>' +
        create,
    )
    return
  }
  open(
    '実験を割り当てる',
    studySelector(b, false) +
      '<small>選択した実験にこの検証案を割り当てます。結果の登録後は、次の実行計画や図表を作成する前に結果の解釈を記録してください。</small>' +
      create,
    '実験を割り当てる',
    async (x) => (await call('bind', { ...ref(p), token: b.token, ...target(b, x.study) })).id,
  )
}

async function choose(id, focus = false) {
  const seq = ++version,
    v = item(id),
    p = plan(id)
  active = v || p ? id : null
  const previousTab = tab
  if (active) tab = p ? 'plans' : v.kind === 'question' ? 'questions' : 'parts'
  if (!focus || previousTab !== tab) list()
  else {
    $('#results [aria-pressed=true]')?.setAttribute('aria-pressed', 'false')
    for (const row of document.querySelectorAll('#results .indexEntry'))
      if (row.dataset.go === active) row.setAttribute('aria-pressed', 'true')
  }
  const url = new URL(location.href)
  if (active) url.searchParams.set('id', id)
  else url.searchParams.delete('id')
  history.replaceState(null, '', url)
  detail.inert = true
  try {
    if (p) await planDetail(p, seq)
    else if (v) itemDetail(v)
    else detail.innerHTML = intro()
  } catch (e) {
    if (seq !== version) return
    detail.replaceChildren()
    throw e
  } finally {
    if (seq === version) detail.inert = false
  }
  if (seq !== version) return
  if (focus) {
    detail.focus({ preventScroll: true })
    detail.scrollIntoView({ block: 'start' })
  }
}
function loadSources() {
  const version = loadVersion
  return (loadingSources ??= call('sources')
    .then((sources) => {
      if (version !== loadVersion) return
      catalog = sources
      bySource = new Map(catalog.map((v) => [v.key, v]))
    })
    .catch((e) => {
      if (version === loadVersion) {
        loadingSources = null
        $('#notice').textContent = '原稿・文献の取得に失敗しました。' + e.message
      }
    }))
}
async function load(id = active || params.get('id')) {
  $('#notice').textContent = ''
  const load = ++loadVersion
  const next = initialData('board') ?? (await call('board'))
  if (load !== loadVersion) return
  board = next
  loadingSources = null
  catalog = board.sources ?? []
  if (sourceKey || board.items.some((v) => v.sources?.some((k) => /^(paper|ref):/.test(k))))
    await loadSources()
  if (load !== loadVersion) return
  findings.clear()
  for (const f of board.findings) {
    if (!findings.has(f.plan)) findings.set(f.plan, [])
    findings.get(f.plan).push(f)
  }
  bySource = new Map(catalog.map((v) => [v.key, v]))
  nodes = new Map(board.items.map((v) => [v.id, v]))
  plans = new Map(board.plans.map((v) => [v.id, v]))
  searchText.clear()
  $('#inbox').innerHTML = board.inbox.length
    ? `<summary>要素の抽出候補 · ${board.inbox.length}${board.inbox.length === 100 ? ' 件まで' : ' 件'}</summary>${board.inbox.map((r, i) => `<article>${runLink(r, r.run, r.rev)} · ${{ completed: '完了', failed: '失敗', cancelled: '中止' }[r.state]}<p>${esc(r.variant)}　${esc(r.summary)}</p><button data-extract="${i}">要素を抽出</button></article>`).join('')}`
    : ''
  $('#inbox').hidden = !board.inbox.length
  const s = source(sourceKey)
  const linked = board.plans.find((p) => p.study && 'study:' + p.study === sourceKey)
  $('#context').innerHTML = s
    ? `<div class="actions">${linkSource(s.key)}${linked ? goto(linked.id, '関連する検証案') : '<button data-new="method">この資料から要素を抽出</button>'}</div>`
    : ''
  const originItems = board.items.filter((v) => !v.archived && v.sources?.includes(sourceKey))
  if (s && originItems.length)
    $('#context').insertAdjacentHTML(
      'beforeend',
      `<div class="links">${originItems.map((v) => goto(v.id, esc(v.title))).join('')}</div>`,
    )
  await choose(
    id ||
      linked?.id ||
      originItems[0]?.id ||
      board.plans.find(pending)?.id ||
      parts()[0]?.id ||
      questions()[0]?.id ||
      board.plans[0]?.id,
  )
}
filter.oninput = list
document.addEventListener('click', async (e) => {
  const el = e.target.closest('button')
  if (!el) return
  const d = el.dataset
  try {
    if (d.tab) {
      tab = d.tab
      list()
    }
    if (d.new) await edit(d.new)
    if (d.extract) await edit('method', {}, board.inbox[Number(d.extract)])
    if (d.go) await choose(d.go, true)
    switch (d.act) {
      case 'reload':
        await load()
        break
      case 'edit':
        await edit(item(active).kind, item(active))
        break
      case 'close':
        dialog.close()
        break
      case 'compose':
        await compose(item(active))
        break
      case 'share': {
        const p = plan(active)
        open(
          '検証案の共有',
          checkbox('shared', labAuthor(p) ? '検証案をローカル MCP と実験の共有先（研究室）に共有する' : '検証案と過去の共有コメントをローカル MCP に共有する', p.shared) +
            '<small>目的と要素は、検証案で参照した版と最新版の両方で共有を許可してください。判断の根拠は非公開です。</small>',
          '保存',
          async (x) => (await call('share-plan', { ...ref(p), shared: !!x.shared })).id,
        )
        break
      }
      case 'bind':
        await bind(plan(active))
        break
      case 'history': {
        const entries = await call('history', { id: active })
        open(
          '変更履歴',
          entries
            .map(
              (v) =>
                `<article><small>v${v.rev} · ${date(v.updated)} · ${v.editor === 'local' ? 'エージェント' : '自分'}</small><h3>${esc(v.title)}</h3>${tags(v.tags)}${facts(v, v.kind === 'question' ? 'origin value need' : 'origin input capability limits')}</article>`,
            )
            .join(''),
        )
        break
      }
    }
  } catch (e) {
    showError(e)
  }
})
load().catch(showError)
