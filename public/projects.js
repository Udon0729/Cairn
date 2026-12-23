import {
  initialData,
  navigation,
  figure,
  $,
  api,
  esc,
  id,
  params,
  request,
  say,
  date,
  calendarDay,
  dueField,
  edit as jump,
} from './source.js'

navigation('projects')

const tabs = {
  topics: '研究テーマ',
  evidence: '主張・投稿版',
  reviews: '査読対応',
  submit: '投稿用 ZIP',
  backup: 'バックアップ',
}
const tab = Object.hasOwn(tabs, params.get('tab')) ? params.get('tab') : 'topics'
const content = $('#content'),
  tools = $('#tools'),
  dialog = $('dialog')
const today = new Date().toLocaleDateString('sv-SE')
const badge = (d) => (d ? `<span class="mark ${d < today ? 'late' : ''}">${esc(calendarDay(d))}</span>` : '')
const option = (value, label, selected) =>
  `<option value="${esc(value)}" ${value === selected ? 'selected' : ''}>${esc(label)}</option>`
const tick = (key, value, label, on) =>
  `<label class="tick"><input type="checkbox" name="${key}" value="${esc(value)}" ${on ? 'checked' : ''}>${esc(label)}</label>`
const note = (msg) => `<section class="panel">${msg}</section>`
function run(fn) {
  return async (e) => {
    e?.preventDefault()
    const button = e?.submitter || e?.currentTarget
    if (button) button.disabled = true
    say('')
    $('#error').textContent = ''
    try {
      await fn(e)
    } catch (err) {
      if (dialog.open) {
        $('#error').textContent = err.message
        dialog.scrollTop = 0
      } else say(err.message, true)
    } finally {
      if (button) button.disabled = false
    }
  }
}
function edit(title, html, save) {
  $('dialog h2').textContent = title
  $('#error').textContent = ''
  $('#editor').innerHTML = `<form>${html}<button class="primary">保存</button></form>`
  $('#editor form').onsubmit = run(async (e) => {
    await save(new FormData(e.target))
    dialog.close()
  })
  dialog.showModal()
  dialog.scrollTop = 0
}
$('#close').onclick = () => dialog.close()
function download(blob, name) {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 60000)
}
async function zip(route, payload) {
  say('ZIP を準備しています…')
  const res = await api('/' + route, payload)
  const name = res.headers.get('content-disposition')?.match(/filename="([^"]+)"/)?.[1]
  if (!name) throw Error('ファイルを取得できません')
  download(await res.blob(), name)
  say('ダウンロードを開始しました。保存先で内容を確認してください。')
}
let catalog
async function themes() {
  catalog = initialData('topics') ?? (await api('/topics'))
  tools.innerHTML = '<button class="primary" id="new">＋ テーマを作成</button>'
  $('#new').onclick = () => editTopic()
  renderThemes()
}
function renderThemes() {
  const { papers, studies, refs, topics } = catalog
  function card(t) {
    const related = papers.filter((p) => t.papers.includes(p.id))
    const experiments = studies.filter(
      (s) => t.studies.includes(s.study) || t.papers.includes(s.project),
    )
    const citations = refs.filter((p) => t.refs.includes(p.id))
    const done = t.tasks.filter((a) => a.done).length
    const group = (title, links) =>
      `<section><b>${title} · ${links.length}</b>${links.join('') || '<p class="hint">未登録</p>'}</section>`
    return note(`<div class="row"><div><h2 id="topic-${t.id}">${esc(t.title)}</h2><a href="explore.html?source=topic:${t.id}">研究探索 ↗</a>${badge(t.due)}</div><button data-edit="${t.id}">編集</button></div>
 <p class="lineText">${esc(t.note)}</p>
 <div class="links">
 ${group(
   '原稿',
   related.map(
     (p) =>
       `<a href="./?detail=${p.id}">${esc(p.name)} ↗<br><small>${esc(p.phase)}　${esc(calendarDay(p.due))}</small></a><a href="?tab=evidence&project=${p.id}">主張・投稿版 ↗</a>`,
   ),
 )}
 ${group(
   '実験',
   experiments.map(
     (s) =>
       `<a href="experiments.html?study=${encodeURIComponent(s.study)}">${esc(s.question)} ↗<br><small>${esc(s.dataset)} · ${esc(s.metric)}</small></a>`,
   ),
 )}
 ${group(
   '文献',
   citations.map((p) => `<a href="library.html?paper=${p.id}">${esc(p.title)} ↗</a>`),
 )}
 </div>
 <p><b>タスク</b>　${done} / ${t.tasks.length}</p>
 ${t.tasks.length ? `<progress max="${t.tasks.length}" value="${done}" aria-label="タスク進捗"></progress>` : '<small>編集から次の作業を追加できます。</small>'}
 ${t.tasks.map((a, i) => `<label class="tick"><input type="checkbox" data-topic="${t.id}" data-index="${i}" ${a.done ? 'checked' : ''}><span>${esc(a.title)}${a.owner ? ` · <b>${esc(a.owner)}</b>` : ''}${a.handoff ? `<br><small>${esc(a.handoff)}</small>` : ''}</span>${a.done ? '' : badge(a.due)}</label>`).join('')}`)
  }
  const archived = topics.filter((t) => t.archived)
  content.innerHTML =
    topics
      .filter((t) => !t.archived)
      .sort((a, b) => (a.due || 'z').localeCompare(b.due || 'z'))
      .map(card)
      .join('') ||
    `<section class="empty">${figure('projects')}<h2>研究テーマの登録</h2>
      <p>原稿・実験・文献をテーマごとに分類し、締切とタスクを管理できます。</p>
      <button id="first">テーマを作成</button></section>`
  if ($('#first')) $('#first').onclick = () => editTopic()
  if (archived.length)
    content.insertAdjacentHTML(
      'beforeend',
      `<details><summary>保管済み · ${archived.length}</summary><div class="stack">${archived.map(card).join('')}</div></details>`,
    )
  for (const b of content.querySelectorAll('[data-edit]'))
    b.onclick = () => editTopic(topics.find((t) => t.id === b.dataset.edit))
  for (const box of content.querySelectorAll('[data-topic]'))
    box.onchange = run(async () => {
      const t = topics.find((t) => t.id === box.dataset.topic)
      const tasks = t.tasks.map((a, i) =>
        i === +box.dataset.index ? { ...a, done: box.checked } : a,
      )
      try {
        await saveTopic({ ...t, tasks })
      } catch (e) {
        box.checked = !box.checked
        throw e
      }
    })
}
async function saveTopic(input) {
  const item = await api('/topics', input)
  catalog.topics = [item, ...catalog.topics.filter((t) => t.id !== item.id)]
  renderThemes()
}
function editTopic(t = { rev: 0, tasks: [] }) {
  function choices(key, label, options) {
    const selected = t[key] || []
    const missing = selected.filter((id) => !options.some(([k]) => k === id))
    return `<details><summary>${label} · ${selected.length}</summary><div class="choices">${[...options, ...missing.map((k) => [k, '利用不可 · ' + k])].map(([k, l]) => tick(key, k, l, selected.includes(k))).join('') || '登録なし'}</div></details>`
  }
  const task = (a = {}) =>
    `<div class="task"><input type="checkbox" aria-label="完了" ${a.done ? 'checked' : ''}><input type="text" required maxlength="400" aria-label="タスク" placeholder="次の作業" value="${esc(a.title)}">${dueField(a.due, 'タスクの締切', true)}<button type="button" aria-label="タスクを削除">×</button>
    <input class="assignment" aria-label="担当" maxlength="100" placeholder="担当者・Agent" value="${esc(a.owner)}"><input class="assignment" aria-label="引継事項" maxlength="500" placeholder="進捗・引継事項" value="${esc(a.handoff)}"></div>`
  edit(
    '研究テーマ',
    `<label>テーマ名<input name="title" required maxlength="150" value="${esc(t.title)}"></label>
 ${dueField(t.due, '締切')}<label>目的・メモ<textarea name="note" maxlength="4000">${esc(t.note)}</textarea></label>
 ${choices(
   'papers',
   '原稿',
   catalog.papers.map((p) => [p.id, p.name]),
 )}
 ${choices(
   'studies',
   '実験',
   catalog.studies.map((s) => [s.study, s.question]),
 )}
 <small>原稿に関連する実験は自動で表示されます。</small>
 ${choices(
   'refs',
   '文献',
   catalog.refs.map((p) => [p.id, p.title]),
 )}
 <div id="tasks">${t.tasks.map(task).join('')}</div>
 <button type="button" id="addTask">＋ タスク</button>
 ${t.id ? tick('archived', 'yes', '保管する', t.archived) : ''}`,
    async (data) => {
      const tasks = [...document.querySelectorAll('.task')].map((row) => {
        const [done, title, owner, handoff] = row.querySelectorAll(':scope > input')
        const due = row.querySelector('input[type=date]')
        return {
          title: title.value,
          due: due.value,
          done: done.checked,
          owner: owner.value,
          handoff: handoff.value,
        }
      })
      await saveTopic({
        id: t.id,
        rev: t.rev,
        title: data.get('title'),
        note: data.get('note'),
        due: data.get('due'),
        tasks,
        archived: data.has('archived'),
        papers: data.getAll('papers'),
        studies: data.getAll('studies'),
        refs: data.getAll('refs'),
      })
    },
  )
  $('#addTask').onclick = () => {
    $('#tasks').insertAdjacentHTML('beforeend', task())
    $('#tasks .task:last-child input[type=text]').focus()
  }
  $('#tasks').onclick = (e) => {
    if (e.target.closest('button')) e.target.closest('.task').remove()
  }
}

const stages = { open: '未対応', draft: '回答案', resolved: '対応済み' }
let reviews = []
async function review() {
  reviews = await request('reviews')
  drawReviews()
}
function drawReviews(active) {
  const rounds = [...new Set(reviews.map((r) => r.round))]
  const round = active || rounds[0]
  const list = reviews.filter((r) => r.round === round).reverse()
  const n = list.filter((r) => r.state === 'resolved').length
  content.innerHTML =
    `<div class="actions"><button class="primary" id="addComment">＋ コメント</button>
 ${rounds.length ? `<select id="round" aria-label="査読ラウンド">${rounds.map((r) => option(r, r, round)).join('')}</select><button id="letter">回答書を保存</button><span class="mark">${n} / ${list.length} 対応済み</span>` : ''}
 <a class="btn" href="versions.html?project=${id}">PDF 履歴</a></div>` +
    (list
      .map((r, i) =>
        note(`<div class="row"><b>${esc(r.reviewer)} · #${i + 1}</b><span class="mark">${stages[r.state]}</span></div>
 <p class="lineText">${esc(r.comment)}</p><small>${esc(r.file)}　${esc(r.location)}</small>
 <p class="lineText">${esc(r.answer) || '回答を記入してください'}</p>
 <div class="actions"><button data-edit="${i}">回答・編集</button><button data-diff="${i}">修正差分</button><small>${date(r.updated)}</small></div><pre hidden></pre>`),
      )
      .join('') ||
      note(
        '<h2>査読コメントを記録</h2><p>登録時の原稿を保存します。対応済みにするまで最新の TeX と比較できます。回答はローカルで編集し、ラウンド単位でエクスポートできます。</p>',
      ))
  $('#addComment').onclick = () => editReview({ round: round || 'Round 1', rev: 0 })
  if (!rounds.length) return
  $('#round').onchange = (e) => drawReviews(e.target.value)
  $('#letter').onclick = () => {
    const md = [
      '# Response to reviewers',
      '',
      round,
      ...list.flatMap((r, i) => [
        '',
        `## ${r.reviewer} — ${i + 1}`,
        '',
        r.comment
          .split('\n')
          .map((line) => '> ' + line)
          .join('\n'),
        '',
        r.state === 'resolved' ? '**Response**' : '**DRAFT — unresolved**',
        '',
        r.answer || '[Response pending]',
        '',
        r.location ? '**Location** ' + r.location : '',
      ]),
    ].join('\n')
    download(
      new Blob([md], { type: 'text/markdown' }),
      n === list.length ? 'response.md' : 'response-draft.md',
    )
  }
  for (const b of content.querySelectorAll('[data-edit]'))
    b.onclick = () => editReview(list[b.dataset.edit])
  for (const b of content.querySelectorAll('[data-diff]'))
    b.onclick = run(async () => {
      const pre = b.parentElement.nextElementSibling
      if (!pre.hidden) {
        pre.hidden = true
        return
      }
      const result = await request('revision-diff', { id: list[b.dataset.diff].id })
      pre.textContent =
        result.from.slice(0, 10) +
        ' → ' +
        result.to.slice(0, 10) +
        '\n' +
        (result.patch || '検査対象の TeX に差分はありません。')
      pre.hidden = false
    })
}
function editReview(r) {
  edit(
    '査読コメント',
    `<div class="pair"><label>ラウンド<input name="round" required maxlength="80" value="${esc(r.round)}"></label>
 <label>査読者<input name="reviewer" required maxlength="100" placeholder="Reviewer 1" value="${esc(r.reviewer)}"></label></div>
 <label>コメント<textarea name="comment" required maxlength="12000" rows="4">${esc(r.comment)}</textarea></label>
 <label>対象ファイル（空欄なら全 TeX）<input name="file" placeholder="main.tex" value="${esc(r.file)}"></label>
 <label>修正箇所<input name="location" placeholder="Section 3, p. 4" maxlength="300" value="${esc(r.location)}"></label>
 <label>回答<textarea name="answer" maxlength="16000" rows="6">${esc(r.answer)}</textarea></label>
 <label>進捗<select name="state">${Object.entries(stages)
   .map(([k, v]) => option(k, v, r.state))
   .join('')}</select></label>
 <small>対応済みにすると比較先を固定します。再開すると最新の原稿に戻ります。差分は UTF-8、各 1 MiB 未満の TeX が対象です。</small>`,
    async (data) => {
      const item = await request('comment', { id: r.id, rev: r.rev, ...Object.fromEntries(data) })
      if (r.id) reviews[reviews.indexOf(r)] = item
      else reviews.unshift(item)
      drawReviews(item.round)
    },
  )
}
const runLabel = (r) => `${r.key} · ${r.variant} · ${r.metric} ${r.score}${r.unit} · v${r.rev}`
const runUrl = (r) =>
  `experiments.html?study=${encodeURIComponent(r.study)}&run=${encodeURIComponent(r.run)}&revision=${r.rev}`
const preflight = `./?detail=${id}&preflight`
function timeline(s) {
  const events = [
    ...s.events.map((r) => [
      r.date,
      `実験 · ${r.study}/${r.run} · v${r.rev} · ${r.state}`,
      runUrl(r),
    ]),
    ...s.reviews.map((r) => [
      r.date,
      `査読対応 · ${r.round} · ${r.reviewer}`,
      `?tab=reviews&project=${id}`,
    ]),
    ...s.versions.map((r) => [r.date, 'PDF 生成', `api/${id}/${r.key}.pdf`]),
    ...s.backups.map((r) => [r.date, '原稿の保存', `api/${id}/${r.key}.zip`]),
    ...s.releases.map((r) => [r.updated, '投稿版 · ' + r.title, `api/${id}/${r.pdf}.pdf`]),
    ...s.claims.map((c) => [c.updated, '主張 · ' + c.title, '#claim-' + c.id]),
  ].sort((a, b) => Date.parse(b[0]) - Date.parse(a[0]))
  const size = [...s.versions, ...s.backups].reduce((sum, v) => sum + (v.size || 0), 0)
  return note(`<details><summary>研究タイムライン · 直近 ${Math.min(100, events.length)} 件</summary>
 <p class="hint">原稿 ZIP ${s.backups.length} 件・PDF ${s.versions.length} 件 · 合計 ${(size / 1048576).toFixed(1)} MiB<br>主張・査読対応は各項目の最終更新を表示します。</p>
 ${events
   .slice(0, 100)
   .map(
     ([at, label, url]) =>
       `<p><small>${esc(date(at, true))}</small>　<a href="${esc(url)}">${esc(label)} ↗</a></p>`,
   )
   .join('')}</details>`)
}
async function evidence(mode = 'open') {
  let s
  for (let retry = 0; ; retry++) {
    try {
      s = await request('evidence', { cached: mode === 'cached', refresh: mode === 'refresh' })
      break
    } catch (err) {
      if (err.status !== 423 || retry >= 3) throw err
      await new Promise((resolve) => setTimeout(resolve, 300 * (retry + 1)))
    }
  }
  const claims = s.claims.filter((c) => !c.archived)
  const archived = s.claims.filter((c) => c.archived)
  const runs = Object.values(s.runs)
  const pending = claims.filter((c) => c.issues.length)
  const card = (c) =>
    note(`<div class="row"><h2 id="claim-${c.id}">${esc(c.title)}</h2>
  <button data-claim="${c.id}">${c.archived ? '再登録' : '編集・確認'}</button></div>
  ${c.archived ? '' : `<span class="mark ${c.issues.length ? 'late' : ''}">${c.issues.length ? '要確認' : '登録内容と一致'}</span>`}
  <small>　${date(c.updated)} · v${c.rev}</small>　<a href="explore.html?source=claim:${c.id}">研究探索 ↗</a>
  ${(c.issues || []).map((i) => `<p class="error">${esc(i)}</p>`).join('')}
  ${c.file ? `<blockquote class="lineText">${esc(c.quote)}</blockquote>${c.line ? `<button data-jump="${c.id}">${esc(c.file)} · ${c.line} 行を開く ↗</button>` : esc(c.file)}` : ''}
  <div class="links">${c.runs.map((r) => `<section>実験<a href="${runUrl(r)}">${esc(runLabel(r))} ↗</a><small>${esc(r.dataset)} · ${esc(r.code)} ${r.complete ? '' : '· 再現情報を要確認'}</small></section>`).join('')}
  ${c.refs.map((p) => `<section>文献 · ${esc(p.key)}<a href="library.html?paper=${encodeURIComponent(p.id)}">${esc(p.title)} ↗</a></section>`).join('')}</div>
  ${c.note ? `<p class="lineText">${esc(c.note)}</p>` : ''}`)
  content.innerHTML =
    `<div class="actions"><button class="primary" id="addClaim">＋ 主張を登録</button><button id="recheck">最新原稿で再照合</button>
  <a class="btn" href="experiments.html?project=${id}">実験ノート</a><a class="btn" href="${preflight}">投稿前チェック</a></div>` +
    note(`<div class="row"><h2>主張 ${claims.length} 件</h2><span class="mark ${pending.length ? 'late' : ''}">要確認 ${pending.length} 件</span></div>
  <p>本文の抜粋に実験や文献をリンクします。同じ手法で新しい実行が完了したら、条件と結果を比較して採用する根拠を選び直してください。</p>
  <small>原稿版 ${date(s.backups[0].date)} · 登録した箇所と Cairn の識別子付き数値を照合します。主張の妥当性はご自身で確認してください。</small>
  <details ${s.audit.state === 'warn' ? 'open' : ''}><summary>図表・本文の数値　${esc(s.audit.summary)}</summary>
  ${s.audit.details.map((d) => `<p>${esc(d)}</p>`).join('')}${s.audit.hidden ? 'ほか ' + s.audit.hidden + ' 件' : ''}
  ${s.audit.links.map((r) => `<a class="btn" href="${runUrl({ ...r, rev: r.revision })}">${esc(r.study + '/' + r.run)} · ${r.score} ↗</a>`).join('')}</details>
  <details><summary>完了した実行 ${runs.length} 件 · 再現情報を要確認 ${runs.filter((r) => !r.complete).length} 件</summary>
  <small>コマンド、依存環境、データ版が未記入、またはコードに未コミットの変更がある場合に表示します。</small>
  ${runs.map((r) => `<p><a href="${runUrl(r)}">${esc(runLabel(r))} ↗</a> ${r.complete ? '' : '要確認'}</p>`).join('') || '<p>実験ノートで原稿を関連付けてください。</p>'}</details>
  ${s.omitted.length ? `<p class="error">未検査 · ${esc(s.omitted.join(', '))}</p>` : ''}`) +
    pending
      .concat(claims.filter((c) => !c.issues.length))
      .map(card)
      .join('') +
    (archived.length
      ? `<details><summary>保管した主張 · ${archived.length}</summary>${archived.map(card).join('')}</details>`
      : '') +
    note(`<div class="row"><h2>投稿版の記録</h2>${s.report.version ? '<button id="freeze">この版を固定</button>' : ''}</div>
  <p>${s.report.version ? `${date(s.report.date)} の投稿前チェック · ${esc(s.report.profile?.venue || '個人設定')} <a class="btn" href="api/${id}/${s.report.version}.pdf">PDF を確認</a>` : `現在の原稿で <a class="btn" href="${preflight}">投稿前チェック</a> を行うと固定できます。`}</p>
  <small>固定すると原稿、検査時の PDF、投稿条件、主張と実験記録を保存します。記録 ZIP には非公開情報が含まれます。提出には「投稿用 ZIP」をお使いください。</small>
  ${s.releases
    .map(
      (
        r,
      ) => `<div class="release"><b>${esc(r.title)}</b><br><small>${esc(date(r.updated, true))} · 主張 ${r.claims} 件 · 実行 ${r.runs} 件</small>
  <div class="actions"><a class="btn" href="api/${id}/${r.pdf}.pdf">PDF</a>
  <a class="btn" download="private-record-${r.id}.zip" href="api/${id}/release-${r.id}.zip">非公開の記録 ZIP</a></div></div>`,
    )
    .join('')}`) +
    timeline(s)
  $('#addClaim').onclick = () => editClaim(s)
  $('#recheck').onclick = run(() => evidence('refresh'))
  for (const b of content.querySelectorAll('[data-claim]'))
    b.onclick = () =>
      editClaim(
        s,
        s.claims.find((c) => c.id === b.dataset.claim),
      )
  for (const b of content.querySelectorAll('[data-jump]'))
    b.onclick = run(() => {
      const c = s.claims.find((c) => c.id === b.dataset.jump)
      return jump(s.hash, c.file, c.line)
    })
  if ($('#freeze'))
    $('#freeze').onclick = () =>
      edit(
        '投稿版を固定',
        `<p>${esc(s.check.summary)}<br>${esc(s.audit.summary)}</p>
    <label>記録名<input name="title" required maxlength="150" placeholder="投稿先・ラウンド・日付"></label>
    <label class="tick"><input type="checkbox" required name="confirm">検査時の PDF と現在の根拠・要確認事項を確認しました。以後の編集や再実験は反映されません。</label>`,
        async (data) => {
          await request('freeze', {
            review: s.review,
            title: data.get('title'),
            confirm: data.has('confirm'),
          })
          await evidence('cached')
        },
      )
}
function editClaim(s, c = { rev: 0, runs: [], refs: [] }) {
  function choices(k, label, values, key, format) {
    const chosen = c[k].map((v) => v[key])
    const missing = c[k].filter((v) => !Object.hasOwn(values, v[key]))
    return `<details open><summary>${label} · ${Object.keys(values).length}</summary>
  ${missing.map((v) => `<p class="error">利用不可 · ${esc(format(v))}（保存時に解除）</p>`).join('')}
  <div class="choices">${
    Object.values(values)
      .map((v) => tick(k, v[key], format(v), chosen.includes(v[key])))
      .join('') || '登録なし'
  }</div></details>`
  }
  edit(
    c.archived ? '主張を再登録' : '主張と根拠',
    `<label>主張・仮説<input name="title" maxlength="400" required value="${esc(c.title)}"></label>
 <label>原稿の位置<select name="file">${option('', '本文未指定', c.file)}${s.files.map((f) => option(f, f, c.file)).join('')}</select></label>
 <label>TeX 本文の抜粋<textarea name="quote" rows="3" maxlength="3000" placeholder="ファイル内で一意に見つかる部分を貼り付け">${esc(c.quote)}</textarea></label>
 <small>ファイルと抜粋を空欄にして、執筆前の仮説も登録できます。</small>
 ${choices('runs', '実験', s.runs, 'key', runLabel)}
 ${choices('refs', '文献', s.refs, 'id', (p) => p.key + ' · ' + p.title)}
 <label>根拠・採用理由<textarea name="note" maxlength="3000">${esc(c.note)}</textarea></label>
 ${c.id && !c.archived ? tick('archived', 'yes', 'この主張を保管して照合から外す（編集内容は破棄）', false) : ''}
 <label class="tick"><input type="checkbox" required>選択した根拠と現在の実験結果を確認しました</label>`,
    async (data) => {
      await request('claim', {
        ...Object.fromEntries(data),
        archived: data.has('archived'),
        runs: data.getAll('runs'),
        refs: data.getAll('refs'),
        id: c.id,
        rev: c.rev,
        hash: s.hash,
        token: s.token,
      })
      await evidence('cached')
    },
  )
}
async function track() {
  await evidence()
  const feed = new EventSource('api/experiment-feed')
  let timer,
    dirty = false
  function refresh() {
    dirty = true
    clearTimeout(timer)
    timer = setTimeout(() => {
      if (dialog.open || document.hidden) return
      dirty = false
      run(() => evidence('cached'))()
    }, 600)
  }
  feed.onerror = () => {
    dirty = true
  }
  feed.onmessage = (e) => {
    if (e.data === 'update' || dirty) refresh()
  }
  document.addEventListener('visibilitychange', refresh)
  dialog.addEventListener('close', () => {
    if (dirty) refresh()
  })
}

async function submission() {
  const s = await request('package-options', {})
  if (!s.mains.length) throw Error('出力対象のメイン TeX ファイルが見つかりません')
  content.innerHTML = note(`<form id="package">
 <label>出力<select name="kind"><option value="source">投稿用ソース ZIP</option><option value="blind">匿名版 · PDF のみ</option><option value="final">カメラレディ版 · PDF とソース</option></select></label>
 <div class="pair"><label>メインファイル<select required name="main">${s.mains
   .map((f) => option(f, f, s.main))
   .join('')}</select></label>
 <label>コンパイラ<select name="compiler">${['pdflatex', 'lualatex', 'xelatex', 'platex'].map((f) => option(f, f, s.compiler)).join('')}</select></label></div>
 <div id="instructions"></div>
 <details open><summary>対象ファイル · ${s.files.length} 件</summary>
 <div class="choices">${s.files.map((f) => tick('files', f, f, true)).join('')}</div></details>
 <details><summary>自動除外 · ${s.excluded.length} 件</summary><pre>${esc(s.excluded.join('\n'))}</pre></details>
 <small>原稿のコピーを使用します。独自の latexmk 設定は適用されません。提出条件や出力を必ず目視確認してください。</small>
 <label class="tick"><input required type="checkbox" name="confirm">選択したファイルと出力形式を確認しました</label>
 <button class="primary">ZIP を生成して保存</button></form>`)
  const form = $('#package')
  function mode() {
    const kind = form.elements.kind.value
    form.elements.compiler.disabled = kind === 'source'
    $('#instructions').innerHTML =
      kind === 'blind'
        ? `<p>標準的な \\author を Anonymous に置換し、\\PapersAnonymous を定義します。検出できない氏名・画像・謝辞が残ることがあります。匿名性の最終確認が必要です。</p>
 <label>氏名・所属・メールなどの検索語（カンマ区切り）<textarea required name="terms" maxlength="500"></textarea></label>`
        : kind === 'final'
          ? '<p>著者情報を保持し、\\PapersCameraReady を定義します。投稿先固有の最終版オプションは原稿側で設定してください。</p>'
          : '<p>選択したファイルをそのまま収録します。コメント・未使用ファイル・個人情報も含まれます。</p>'
  }
  form.onchange = (e) => {
    if (e.target.name === 'kind') mode()
    if (e.target.name !== 'confirm') form.elements.confirm.checked = false
  }
  mode()
  form.onsubmit = run(async () => {
    const data = new FormData(form)
    await zip(id + '/package', {
      ...Object.fromEntries(data),
      hash: s.hash,
      files: data.getAll('files'),
      confirm: data.has('confirm'),
    })
  })
}
async function backup() {
  const s = initialData('backup') ?? (await api('/backup'))
  content.innerHTML =
    note(`<h2>バックアップのダウンロード</h2><p>原稿とその履歴、PDF、実験記録、文献、投稿規定、研究テーマ、査読対応を ZIP にまとめます。復旧手順は README にあります。</p>
 <p class="hint">非公開データを含む暗号化されていないファイルです。信頼できる端末の暗号化されたストレージに保管してください。研究室の生データ、CE のコメント履歴、認証情報、Git の連携状態は含みません。</p><button class="primary" id="download">バックアップを保存</button>`) +
    note(`<h2>外部ドライブへの定期バックアップ</h2><p>${s.configured ? '設定済み · 1 日ごとに保存' : '未設定 · NixOS 側で保存先のマウントを指定してください。'}</p>
 ${s.last ? `<p>前回の保存　${date(s.last)} · ${s.count} 原稿 · ${(s.bytes / 1048576).toFixed(1)} MiB</p>` : ''}
 ${s.failed ? `<p class="error">${date(s.failed)} 保存失敗。マウントと空き容量を確認してください。</p>` : ''}
 ${s.configured ? '<button id="save">今すぐ外部ドライブに保存</button>' : ''}`)
  $('#download').onclick = run(() => zip('backup', { op: 'download' }))
  if (s.configured)
    $('#save').onclick = run(async () => {
      await api('/backup', { op: 'save' })
      await backup()
    })
}
async function start() {
  $('h1').textContent = tabs[tab]
  document.title = tabs[tab] + ' · Cairn'
  const short = {
    topics: 'テーマ',
    evidence: '主張・投稿版',
    reviews: '査読',
    submit: '投稿',
    backup: 'バックアップ',
  }
  $('#tabs').innerHTML = Object.entries(tabs)
    .map(
      ([key, label]) =>
        `<a href="?tab=${key}${id && /^[a-f0-9]{24}$/.test(id) ? '&project=' + id : ''}" ${tab === key ? 'aria-current="page"' : ''} aria-label="${label}"><span>${label}</span><span>${short[key]}</span></a>`,
    )
    .join('')
  if (tab === 'topics') return themes()
  if (tab === 'backup') return backup()
  const papers = initialData('choices') ?? (await api('?choices'))
  tools.innerHTML = `<select aria-label="原稿"><option value="">原稿を選択</option>${papers.map((p) => option(p.id, p.name, id)).join('')}</select>`
  $('#tools select').onchange = (e) => location.assign('?tab=' + tab + '&project=' + e.target.value)
  if (!papers.some((p) => p.id === id)) {
    content.innerHTML = note('対象の原稿を選択してください。')
    return
  }
  if (tab === 'evidence') return track()
  return tab === 'reviews' ? review() : submission()
}
run(start)()
