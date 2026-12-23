import {
  initialData,
  navigation,
  figure,
  disclosure,
  $,
  api as call,
  date,
  esc,
  icon,
  params,
  request,
} from './source.js'

navigation('experiments')

const board = $('#board'),
  sheet = $('#sheet'),
  project = $('#project')
const states = {
  planned: '計画中',
  running: '実行中',
  unverified: '未検証',
  completed: '完了',
  failed: '失敗',
  cancelled: '中止',
}
const pill = (state) => '<span class="pill ' + state + '">' + states[state] + '</span>'
const labels = {
  variant: '手法',
  config: '実験条件',
  host: '実行ホスト',
  hardware: 'ハードウェア',
  environment: '依存環境',
  command: '実行コマンド',
  datasetVersion: 'データセットの版',
  reservation: '予約',
  code: 'コードの版',
  started: '開始',
  ended: '終了',
  exitCode: '終了コード',
  expected: '予定件数',
  actual: '実件数',
  missing: '欠損',
  metrics: '追加指標',
  directory: '保存先',
  log: 'ログ',
  result: '結果',
  digest: '結果 SHA-256',
  artifacts: '成果物',
  actor: '記録元',
  updated: '記録日時',
}
let projects = [],
  studies = [],
  selected = params.get('study'),
  offset = 0,
  current,
  sequence = 0,
  filter = '',
  query = '',
  compared = new Set()
async function api(op, data) {
  try {
    return await call('/experiments', { op, ...data })
  } catch (e) {
    if (e.status === 409)
      throw Error('別の画面か Agent が更新しました。開き直して変更内容を確認してください。')
    throw e
  }
}
function error(e) {
  const el = sheet.open ? $('#error') : $('#notice')
  el.textContent = e.message
  if (sheet.open) sheet.scrollTop = 0
}
function modal(title, html) {
  sheet.innerHTML =
    '<div class="heading2"><h2>' +
    esc(title) +
    '</h2><button id="close" class="icon" aria-label="閉じる">' +
    icon('x') +
    '</button></div><div id="error" class="error" role="status"></div>' +
    html
  $('#close').onclick = () => sheet.close()
  if (!sheet.open) sheet.showModal()
  sheet.scrollTop = 0
}
const options = (id, title) =>
  '<option value="">' +
  title +
  '</option>' +
  projects
    .map(
      (p) =>
        '<option value="' +
        p.id +
        '" ' +
        (p.id === id ? 'selected' : '') +
        '>' +
        esc(p.name) +
        '</option>',
    )
    .join('')
function edit(s) {
  modal(
    s ? '共有と原稿の設定' : '新規実験',
    `<form>
 ${s ? '' : '<label>実験 ID<input name="study" required pattern="[a-z0-9][a-z0-9_\\-]{0,63}" placeholder="例　asr-dev-1"></label><label>検証内容<input required name="question" maxlength="500" placeholder="例　雑音除去が単語誤り率に与える影響"></label><label>データセット・分割<input required name="dataset" maxlength="250" placeholder="例　LibriSpeech dev-other"></label><label>主指標<input required name="metric" maxlength="80" placeholder="例　WER"></label><label>単位（任意）<input name="unit" maxlength="30" placeholder="例　%"></label><small>検証内容・データセット・主指標を変更する場合は、新規実験を作成してください。</small><label class="check"><input name="exploration" type="checkbox" checked>検証案と結果の解釈を記録する</label><small>実行を計画する前に「探索」で検証案を設定してください。既存の記録のみを登録する場合はチェックを外せます。</small>'}
 <label>関連する原稿<select name="project">${options(s ? s.project : project.value, '未指定')}</select></label>
 <label class="check"><input name="lab" type="checkbox" ${s?.lab ? 'checked' : ''}>研究室の Agent と共有</label>
 <small>実験記録と履歴はローカル MCP から利用できます。共有を有効にすると、設定済みの全研究室ホストからも閲覧・更新できます。原稿の内容や名前は共有されません。</small>
 <button class="primary">${s ? '保存' : '実験を作成'}</button></form>`,
  )
  $('#sheet form').onsubmit = async (e) => {
    e.preventDefault()
    const form = e.currentTarget,
      values = Object.fromEntries(new FormData(form))
    values.lab = form.elements.lab.checked
    if (!s) values.exploration = form.elements.exploration.checked
    const button = form.querySelector('button')
    button.disabled = true
    try {
      const x = await api(
        s ? 'settings' : 'create',
        s ? { ...values, study: s.study, base: s.rev } : values,
      )
      sheet.close()
      if (project.value !== values.project) project.value = ''
      choose(x.study)
    } catch (e) {
      error(e)
    } finally {
      button.disabled = false
    }
  }
}
function choose(id) {
  selected = id
  offset = 0
  filter = query = ''
  current = null
  compared.clear()
  const url = new URL(location.href)
  url.searchParams.delete('run')
  url.searchParams.delete('revision')
  for (const [k, v] of Object.entries({ study: id, project: project.value }))
    v ? url.searchParams.set(k, v) : url.searchParams.delete(k)
  history.replaceState({}, '', url)
  // Keep the previous study on screen, but never allow actions on it while switching.
  board.inert = true
  refresh().catch(error)
}
function links(peers) {
  $('#links').hidden = !Object.keys(peers).length
  $('#links').innerHTML =
    '<h3>研究室との同期</h3>' +
    Object.keys(peers)
      .map((h) => {
        const x = peers[h],
          up = x && Date.now() - x.time < 16000
        const status = !up
          ? '未接続'
          : x.blocked
            ? '要確認 ' + x.blocked + ' 件'
            : x.pending
              ? '送信待ち ' + x.pending + ' 件'
              : '接続中'
        return (
          '<p class="' +
          (up ? (x.blocked ? 'warn' : 'on') : '') +
          '">' +
          esc(h) +
          '<span>' +
          status +
          '</span></p>'
        )
      })
      .join('')
}
async function refresh() {
  const token = ++sequence
  try {
    await updateStudy(token)
  } finally {
    if (token === sequence && board.inert) {
      if (!current && !$('#first')) board.replaceChildren()
      board.inert = false
    }
  }
}
async function updateStudy(token) {
  const [info] = await Promise.all([initialData('info') ?? api('studies'), projectSetup])
  if (token !== sequence) return
  links(info.peers)
  const visible = info.studies.filter((s) => !project.value || s.project === project.value)
  const id = visible.some((s) => s.study === selected) ? selected : visible[0]?.study
  const first = initialData('runs')
  const data = !id
    ? null
    : first?.study === id && !offset
      ? first
      : await api('runs', { study: id, offset })
  if (token !== sequence) return
  $('#notice').textContent = ''
  if (JSON.stringify(visible) !== JSON.stringify(studies) || selected !== id || !current) {
    studies = visible
    $('#studies').innerHTML = visible
      .map(
        (s) =>
          `<button data-study="${s.study}" aria-pressed="${id === s.study}"><span>${esc(s.question)}</span><small>${s.study} · ${esc(s.metric)}</small></button>`,
      )
      .join('')
    const active = $('#studies [aria-pressed=true]')
    if (active)
      $('#studies').scrollTo(
        active.offsetLeft - $('#studies').offsetLeft,
        active.offsetTop - $('#studies').offsetTop,
      )
  }
  selected = id
  if (!data) {
    if (!$('#first'))
      board.innerHTML = `<div class="paper empty">${figure('experiments')}<h2>実験の登録</h2><p>検証内容と評価指標を登録し、手法や乱数シードごとに結果を比較します。</p><button id="first">実験を作成</button></div>`
    current = null
    return
  }
  if (JSON.stringify(data) === JSON.stringify(current)) return
  const same =
    current?.study === id && current.rev === data.rev && current.gate === data.gate && $('#rows')
  current = data
  if (!same) render()
  rows()
}
function render() {
  const s = current,
    p = projects.find((x) => x.id === s.project)
  board.innerHTML = `<div class="paper caption">
 <div class="kicker2">${icon('flask-conical')}${s.study} · ${s.lab ? '研究室と共有' : 'NixOS のみ'}<button id="edit" class="icon" aria-label="共有と原稿の設定">${icon('settings-2')}</button></div>
 <h2>${esc(s.question)}</h2><div class="description"><span><small>データ</small>${esc(s.dataset)}</span><span><small>主指標</small>${esc(s.metric + ' ' + s.unit)}</span></div>
 <a class="discovery" href="explore.html?study=${s.study}">${icon('compass')}${{ proposal: '探索で検証案を設定', active: '検証案を開く', interpret: '結果を解釈して転用先を確認', recorded: '観察結果と転用先を表示' }[s.gate] || '実験成果の転用先を検討'} ↗</a>
 <button class="disclosure" aria-expanded="false" aria-controls="studyTools">実験の操作・関連原稿</button>
 <div class="actions" id="studyTools"><button id="guide" class="primary">${icon('clipboard')}Agent への指示</button><button id="plot">条件別グラフ</button><button id="publish">${icon('chart-no-axes-combined')}図表を作成</button><button id="handoff">サマリー</button><button id="plan">実行を計画</button>${p ? '<a class="btn" href="./?detail=' + p.id + '">' + icon('notebook-tabs') + esc(p.name) + '</a><a class="btn" href="projects.html?tab=evidence&project=' + p.id + '">主張・投稿版</a>' : ''}</div></div>
 <div class="filters"><input type="search" aria-label="表示中の実行を検索" placeholder="実行を検索" id="query"><select aria-label="状態" id="state"><option value="">全状態</option>${Object.entries(
   states,
 )
   .map(([id, l]) => '<option value="' + id + '">' + l + '</option>')
   .join('')}</select><button id="compare">比較</button></div>
 <div id="rows" class="paper"></div><div class="pager" id="pager"></div>`
  disclosure($('#board .disclosure'))
  $('#query').value = query
  $('#state').value = filter
  $('#query').oninput = (e) => {
    query = e.target.value
    rows()
  }
  $('#state').onchange = (e) => {
    filter = e.target.value
    rows()
  }
}
function rows() {
  const s = current
  const items = s.runs.filter(
    (x) =>
      (!filter || x.state === filter) &&
      [x.variant, x.run, x.host, x.summary, x.target]
        .join(' ')
        .toLowerCase()
        .includes(query.toLowerCase().trim()),
  )
  $('#compare').textContent = '比較 ' + compared.size + '/2'
  $('#compare').disabled = compared.size !== 2
  $('#rows').innerHTML = items.length
    ? `<div class="lineup head"><span></span><span>手法 / 実行 ID</span><span>状態</span><span class="machine">実行先</span><span class="summary">結果・メモ</span><span>${esc(s.metric)}</span></div>` +
      items
        .map(
          (r) => `<div class="lineup">
 <label><input aria-label="${r.run} を比較" type="checkbox" data-compare="${r.run}" ${compared.has(r.run) ? 'checked' : compared.size >= 2 ? 'disabled' : ''}></label>
 <button data-run="${r.run}">${esc(r.variant)}<small>${r.run} · v${r.rev}</small></button><div>${pill(r.state)}<small>${date(r.updated)}</small></div>
 <div class="machine">${esc(r.host)}<small>${esc(r.target)}</small></div><span class="summary">${esc(r.summary)}</span><b>${r.state === 'completed' ? esc(r.score + ' ' + s.unit) : '—'}</b></div>`,
        )
        .join('')
    : '<p class="empty">' +
      (s.runs.length
        ? 'このページに一致する記録がありません。'
        : 'まだ実行記録がありません。「Agent への指示」から記録方法をコピーできます。') +
      '</p>'
  $('#pager').innerHTML =
    (offset ? '<button id="prev">前の100件</button>' : '') +
    (s.nextOffset ? '<button id="more">次の100件</button>' : '')
}
async function handoff(s, offset) {
  const data = await api('report', { study: s.study, offset })
  const notes = [s.question, s.study + ' · ' + s.dataset + ' · ' + s.metric + ' ' + s.unit, '']
  for (const r of data.entries) {
    notes.push(
      r.run + ' · v' + r.rev + ' · ' + states[r.state] + ' · ' + r.variant,
      r.host + ' / ' + r.config + (r.code ? ' / ' + r.code : ''),
    )
    if (r.state === 'completed')
      notes.push(
        s.metric +
          ' ' +
          r.score +
          ' ' +
          s.unit +
          '　出力 ' +
          r.actual +
          '/' +
          r.expected +
          '　欠損 ' +
          r.missing,
      )
    for (const [k, label] of Object.entries({
      summary: '考察',
      next: '次の作業',
      target: '図表',
      directory: '保存先',
      result: '結果',
      log: 'ログ',
      artifacts: '成果物',
      papers: '関連文献',
    })) {
      if (r[k]?.length) notes.push(label + '　' + (Array.isArray(r[k]) ? r[k].join(', ') : r[k]))
    }
    notes.push('')
  }
  const text = notes.join('\n')
  modal(
    '実験のサマリー',
    '<p class="hint">更新順 · ' +
      (data.entries.length
        ? offset + 1 + '〜' + (offset + data.entries.length) + ' 件'
        : '記録なし') +
      '</p><div class="actions"><button id="copy" class="primary">表示分をコピー</button>' +
      (offset ? '<button id="backPage">前へ</button>' : '') +
      (data.nextOffset ? '<button id="nextPage">次へ</button>' : '') +
      '</div><pre>' +
      esc(text) +
      '</pre>',
  )
  if (offset) $('#backPage').onclick = () => handoff(s, offset - 20).catch(error)
  if (data.nextOffset) $('#nextPage').onclick = () => handoff(s, data.nextOffset).catch(error)
  copyButton(text)
}
function chart(r) {
  const lo = Math.min(0, ...r.rows.map((x) => x.mean)),
    hi = Math.max(0, ...r.rows.map((x) => x.mean))
  const x = (n) => 190 + (250 * (n - lo)) / (hi - lo || 1)
  const h = 68 + r.rows.length * 45
  return `<svg xmlns="http://www.w3.org/2000/svg" width="550" height="${h}" viewBox="0 0 550 ${h}" role="img" aria-label="手法別の平均値" font-family="system-ui,sans-serif" font-size="15" fill="#192e30">
 <rect width="550" height="${h}" fill="#f5f8f6" rx="12"/>
 <text x="16" y="26" font-weight="600">${esc(r.metric + ' ' + r.unit)} · Mean</text>
 <path d="M${x(0)} 38 V${h - 22}" stroke="#81928b" />
 ${r.rows
   .map((row, i) => {
     const y = 60 + i * 45
     return `<text x="16" y="${y + 5}">${esc(row.variant.length > 17 ? row.variant.slice(0, 16) + '…' : row.variant)}</text>
 <rect x="${Math.min(x(0), x(row.mean))}" y="${y - 9}" width="${Math.abs(x(row.mean) - x(0))}" height="18" rx="2" fill="${row.best ? '#096055' : '#72afa0'}"/>
 <text x="535" y="${y + 5}" text-anchor="end" font-weight="${row.best ? 700 : 400}">${row.display}</text>`
   })
   .join('')}</svg>`
}
function download(name, text, type) {
  const link = document.createElement('a')
  link.download = name
  link.href = URL.createObjectURL(new Blob([text], { type }))
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 30000)
}
async function publish(s) {
  modal(
    '図表を作成',
    `<p class="hint">${esc(s.dataset)} · ${esc(s.metric + ' ' + s.unit)}　完了した実行だけを集計します。</p><div id="selection">実行を取得中…</div><section id="generated"></section>`,
  )
  const area = $('#selection')
  const records = await api('eligible', { study: s.study })
  if (!area.isConnected) return
  if (!records.length) {
    area.textContent = '完了した実行がありません。終了状態・評価値・出力件数を確認してください。'
    return
  }
  area.innerHTML = `<form id="exportForm">
 <details><summary id="pickCount"></summary><div class="actions"><button type="button" id="pickAll">すべて</button><button type="button" id="pickNone">解除</button></div><div class="pickRuns">
 ${records.map((r) => `<label class="check"><input type="checkbox" name="runs" value="${r.run}" checked><span>${esc(r.variant)}　${r.run} · v${r.rev}　<b>${r.score}</b></span></label>`).join('')}</div></details>
 <div class="renderOpts"><label>良い値の方向<select name="direction"><option value="none">強調しない</option><option value="min">小さいほど良い</option><option value="max">大きいほど良い</option></select></label>
 <label>小数点以下<select name="digits">${Array.from({ length: 7 }, (_, i) => '<option ' + (i === 2 ? 'selected' : '') + '>' + i + '</option>').join('')}</select></label></div>
 <button class="primary">集計してプレビュー</button></form>`
  const form = $('#exportForm'),
    dest = $('#generated')
  let generation = 0
  const update = () => {
    generation++
    dest.replaceChildren()
    $('#pickCount').textContent =
      '実行を選択　' + new FormData(form).getAll('runs').length + ' / ' + records.length
  }
  for (const id of ['pickAll', 'pickNone'])
    $('#' + id).onclick = () => {
      form.querySelectorAll('[name=runs]').forEach((box) => (box.checked = id === 'pickAll'))
      update()
    }
  form.onchange = update
  update()
  form.onsubmit = async (e) => {
    e.preventDefault()
    const ticket = ++generation
    const d = new FormData(form)
    $('#error').textContent = ''
    dest.replaceChildren()
    try {
      const r = await api('render', {
        study: s.study,
        runs: d.getAll('runs'),
        direction: d.get('direction'),
        digits: Number(d.get('digits')),
      })
      if (ticket !== generation || !form.isConnected) return
      const svg = chart(r)
      dest.innerHTML = `<h3>集計結果</h3>${svg}<table><thead><tr><th>手法</th><th>実行数</th><th>平均</th><th>標本SD</th></tr></thead><tbody>${r.rows.map((row) => `<tr><td>${esc(row.variant)}</td><td>${row.n}</td><td>${row.best ? '<b>' + row.display + '</b>' : row.display}</td><td>${row.sd ?? '—'}</td></tr>`).join('')}</tbody></table>
 <p class="hint">同じ手法でコード版と seed 以外の設定が一致する実行を集計。SD は標本標準偏差（n−1）です。1件のときは表示しません。</p>
 <details><summary>根拠と本文用の数値</summary><small>末尾の識別子を含めて行末に貼り付けると投稿前チェックで照合できます。</small>
 ${r.rows.map((row, i) => `<p><b>${esc(row.variant)}</b></p>${row.refs.map((ref) => `<a href="experiments.html?study=${s.study}&run=${ref.run}&revision=${ref.rev}">${ref.run} · v${ref.rev} · ${ref.score} ↗</a>`).join('')}<textarea readonly aria-label="本文用">${esc(r.inline[i])}</textarea>`).join('')}</details>
 <label>出力内容<select id="kind"><option value="both">表とグラフ</option><option value="table">表のみ</option><option value="figure">グラフのみ</option></select></label>
 <textarea readonly id="latex" aria-label="LaTeX"></textarea>
 <div class="actions"><button id="copy">コピー</button><button id="texFile">.tex</button><button id="svgFile">.svg</button></div>
 <div id="proposeArea">${s.project ? '<button id="targetFile">原稿への挿入を準備</button>' : '実験の設定で原稿を選ぶと挿入を提案できます。'}</div>`
      const kind = $('#kind')
      kind.onchange = () => {
        const text = kind.value === 'both' ? r.table + '\n\n' + r.figure : r[kind.value]
        $('#latex').value = text
        $('#copy').textContent = 'コピー'
        copyButton(text)
        $('#texFile').onclick = () => download(s.study + '.tex', text, 'application/x-tex')
      }
      kind.onchange()
      $('#svgFile').onclick = () => download(s.study + '.svg', svg, 'image/svg+xml')
      const target = $('#targetFile')
      if (target)
        target.onclick = async () => {
          target.disabled = true
          try {
            const { hash, files } = await request('references', {}, s.project)
            if (!target.isConnected) return
            const names = Object.keys(files)
              .filter((x) => /\.tex$/i.test(x))
              .sort((a, b) => Number(b === 'main.tex') - Number(a === 'main.tex'))
            if (!names.length) throw Error('挿入できる TeX ファイルがありません')
            $('#proposeArea').innerHTML =
              `<label>挿入するファイル<select id="file">${names.map((x) => '<option>' + esc(x) + '</option>').join('')}</select></label><p class="hint">単独行の % papers:insert があれば置換し、なければ本文末尾に挿入します。承認前に差分を確認できます。</p><button id="submitResult" class="primary">修正案を作成</button>`
            const submit = $('#submitResult')
            submit.onclick = async () => {
              submit.disabled = true
              try {
                await request(
                  'result-propose',
                  { hash, file: $('#file').value, output: r.id, kind: kind.value },
                  s.project,
                )
                const { key } = await request('proposal', undefined, s.project)
                location.assign('./?detail=' + s.project + '&review=' + key)
              } catch (e) {
                error(e)
                submit.disabled = false
              }
            }
          } catch (e) {
            error(e)
            target.disabled = false
          }
        }
      dest.scrollIntoView({ block: 'start' })
    } catch (e) {
      error(e)
    }
  }
}

function guide() {
  const s = current
  const msg = `Cairn の実験「${s.study}」に記録してください。探索の対象ならローカルで cairn_explore の board から始め、要素ごとの転用先と競合仮説を比較してください。brief の studies から今回の実験を選び、propose に study と studyRev を渡してください。未割当の案には bind を使います。人の承認を待たずに、結果を inspect で確認して interpret に各要素の次の検証を残してください。cairn_experiment_report で既存の実行と次の作業を確認し、各条件と seed に固有の run ID を使ってください。研究室では cairn_experiment_prepare で保存先を確保し、logs/run.log、results/metrics.json、figures/、notes/ に集約してください。NixOS では cairn_experiment_record を使います。状態変更前に cairn_experiment_read で最新の rev を取得し、base に指定してください。実行開始と完了を区別し、終了コード・出力予定数と実数・欠損・評価値を検証してから collect または record で記録してください。実行時は認証情報を除いた command、依存環境 environment、データの版 datasetVersion を記録してください。再実験は手法名 variant を揃え、新しい run ID を使ってください。条件・コードの版・考察・次の作業・文献 ID・原稿の図表番号を同じ run にまとめてください。未測定値は補わず、保留中の送信と競合を確認してください。Python では papers.Experiment を使い、finish には検証済みの件数と終了コードを渡してください。図表には cairn_experiment_render を使い、照合用の識別子を残してください。この依頼だけでジョブを起動しないでください。`
  modal(
    'Agent への指示',
    `<p class="hint">${s.lab ? '研究室では cairn-lab、NixOS では cairn-local を使います。' : '研究室で使うには設定から共有を有効にしてください。'}</p><pre>${esc(msg)}</pre><button class="primary" id="copy">指示をコピー</button>`,
  )
  copyButton(msg)
}
function copyButton(msg) {
  $('#copy').onclick = async () => {
    try {
      await navigator.clipboard.writeText(msg)
      $('#copy').textContent = 'コピーしました'
    } catch {
      error(Error('本文を選択してコピーしてください'))
    }
  }
}
function formSave(study, run, base) {
  $('#sheet form').onsubmit = async (e) => {
    e.preventDefault()
    const f = e.currentTarget,
      button = f.querySelector('button')
    button.disabled = true
    try {
      const values = Object.fromEntries(new FormData(f))
      await api('record', { study, base, ...(run ? { run } : {}), ...values })
      sheet.close()
      await refresh()
    } catch (e) {
      error(e)
    } finally {
      button.disabled = false
    }
  }
}
function plan() {
  modal(
    '実行を計画',
    '<p class="hint">予定の記録です。ジョブは起動しません。</p><form>' +
      Object.entries({
        run: '実行 ID（半角小文字・数字・ハイフン・下線）',
        variant: '手法',
        config: '実験条件と seed',
        host: '実行予定ホスト',
        directory: '保存先',
      })
        .map(([k, l]) => '<label>' + l + '<input required name="' + k + '"></label>')
        .join('') +
      '<details><summary>再現手順（任意）</summary><small>秘密情報を除いて記入してください。コマンドを実行する機能はありません。</small><label>実行コマンド<textarea name="command" maxlength="4000"></textarea></label><label>依存環境・ロックファイルの版<textarea name="environment" maxlength="4000"></textarea></label><label>データセットの版<input name="datasetVersion" maxlength="500"></label></details>' +
      '<button class="primary">計画を保存</button></form>',
  )
  formSave(current.study, null, 0)
}
const format = (v) => (typeof v === 'object' ? JSON.stringify(v, null, 2) : v)
async function detail(run, revision) {
  const s = current
  const x = await api('read', { study: s.study, run, revision })
  const live = x.rev === x.latest
  modal(
    run,
    `<div class="statusBar">${pill(x.state)}<b>${esc(s.metric)}　${x.state === 'completed' ? esc(x.score + ' ' + s.unit) : '—'}</b><select id="rev" aria-label="履歴">${Array.from({ length: x.latest }, (_, i) => '<option value="' + (x.latest - i) + '" ' + (x.latest - i === x.rev ? 'selected' : '') + '>v' + (x.latest - i) + (i ? '' : ' · 最新') + '</option>').join('')}</select></div>
 ${x.state === 'completed' && live ? '<button id="pinRun">この実行を比較に追加</button>' : ''}
 ${x.log ? '<button id="copyLog">ログのパスをコピー</button>' : ''}
 <dl>${Object.entries(labels)
   .filter(([k]) => x[k] !== undefined)
   .map(([k, l]) => {
     const value = ['started', 'ended', 'updated'].includes(k) ? date(x[k], true) : format(x[k])
     return '<dt>' + l + '</dt><dd>' + esc(value) + '</dd>'
   })
   .join('')}</dl>
 ${(x.references || []).map(({ id, title }) => '<a href="library.html?paper=' + encodeURIComponent(id) + '">関連文献　' + esc(title) + ' ↗</a>').join('')}
 <form>${Object.entries({ summary: '結果と考察', next: '次にやること', target: '原稿の図表・節' })
   .map(
     ([k, l]) =>
       '<label>' +
       l +
       '<textarea name="' +
       k +
       '" ' +
       (live ? '' : 'readonly') +
       '>' +
       esc(x[k]) +
       '</textarea></label>',
   )
   .join(
     '',
   )}${live ? '<button class="primary">新しい版として保存</button>' : '<small>過去の記録を表示しています。</small>'}</form>`,
  )
  if ($('#copyLog'))
    $('#copyLog').onclick = async (e) => {
      const button = e.currentTarget
      try {
        await navigator.clipboard.writeText(x.log)
        button.textContent = 'コピーしました'
      } catch {
        error(Error('ログのパスを選択してコピーしてください'))
      }
    }
  if ($('#pinRun'))
    $('#pinRun').onclick = () => {
      if (compared.size >= 2 && !compared.has(run)) compared.clear()
      compared.add(run)
      sheet.close()
      rows()
      $('#notice').textContent =
        compared.size === 1
          ? '比較するもう1件を選択してください。'
          : '「比較」で2件の結果を確認できます。'
    }
  $('#rev').onchange = (e) => detail(run, e.target.value).catch(error)
  if (live) formSave(s.study, run, x.rev)
}
async function compare() {
  const s = current
  const pair = await Promise.all([...compared].map((run) => api('read', { study: s.study, run })))
  const [a, b] = pair
  const diff = pair.every((r) => r.state === 'completed')
    ? Number((b.score - a.score).toPrecision(10))
    : null
  modal(
    '実行を比較',
    `<p class="hint">${esc(s.dataset)} · ${esc(s.metric)}　${diff === null ? '差は両方の完了後に表示' : '右 − 左　' + esc((diff > 0 ? '+' : '') + diff + ' ' + (['%', '％'].includes(s.unit) ? 'ポイント' : s.unit))}</p><table><tr><th>実行</th>${pair.map((x) => '<th>' + x.run + ' · v' + x.rev + '</th>').join('')}</tr>${Object.entries(
      {
        variant: '手法',
        score: s.metric,
        config: '条件',
        metrics: '副指標',
        code: 'コード',
        actual: '件数',
        missing: '欠損',
        summary: '考察',
        next: '次の作業',
        target: '図表',
      },
    )
      .map(
        ([k, l]) =>
          '<tr><th>' +
          esc(l) +
          '</th>' +
          pair
            .map(
              (x) =>
                '<td>' +
                esc(k === 'score' && x.state !== 'completed' ? '—' : format(x[k])) +
                '</td>',
            )
            .join('') +
          '</tr>',
      )
      .join('')}</table>`,
  )
}
$('#new').onclick = () => edit()
project.onchange = () => choose(null)
$('#studies').onclick = (e) => {
  const b = e.target.closest('[data-study]')
  if (b) choose(b.dataset.study)
}
board.onchange = (e) => {
  const run = e.target.dataset.compare
  if (run) {
    if (e.target.checked) compared.add(run)
    else compared.delete(run)
    rows()
  }
}
board.onclick = (e) => {
  const b = e.target.closest('button')
  if (!b) return
  if (b.dataset.run) return detail(b.dataset.run).catch(error)
  if (b.id === 'first') edit()
  if (b.id === 'edit') edit(current)
  if (b.id === 'plot') plot(current).catch(error)
  if (b.id === 'publish') publish(current).catch(error)
  if (b.id === 'guide') guide()
  if (b.id === 'handoff') handoff(current, 0).catch(error)
  if (b.id === 'plan') plan()
  if (b.id === 'compare') compare().catch(error)
  if (['more', 'prev'].includes(b.id)) {
    offset += b.id === 'more' ? 100 : -100
    refresh().catch(error)
  }
}
const projectSetup = Promise.resolve(initialData('choices') ?? call('?choices'))
  .catch(() => [])
  .then((papers) => {
    projects = papers
    project.innerHTML = options(params.get('project'), 'すべての原稿')
  })
async function start() {
  await refresh()
  if (current && params.get('study') === current.study && params.has('run'))
    await detail(params.get('run'), params.get('revision') || undefined)
}
start().catch(error)
setInterval(() => {
  if (!sheet.open && !document.hidden) refresh().catch(error)
}, 3500)
// The regular poll remains a fallback and updates peer health.
const feed = new EventSource('api/experiment-feed')
let refreshTimer
feed.onmessage = () => {
  clearTimeout(refreshTimer)
  refreshTimer = setTimeout(() => {
    if (!sheet.open && !document.hidden) refresh().catch(error)
  }, 40)
}

async function plot(s) {
  const rows = await api('chart', { study: s.study })
  modal(
    '条件別グラフ',
    `<p>${esc(s.dataset)} · ${esc(s.metric)} ${esc(s.unit)}</p>
 <small>完了済みの実行のみ。手法・コード版・seed 以外の条件ごとに平均と標本標準偏差を表示します。seed 不明・重複・未コミットは単独表示です。</small>
 <div class="actions"><select id="rank" aria-label="並び順"><option value="0">実行 ID 順</option><option value="1">平均の小さい順</option><option value="-1">平均の大きい順</option></select><input id="match" type="search" aria-label="条件を検索" placeholder="手法・条件・コード版"></div><div id="chart"></div>`,
  )
  function draw() {
    const q = $('#match').value.toLowerCase()
    const visible = rows
      .filter((r) =>
        [r.variant, r.config, r.code, r.datasetVersion, r.environment]
          .join(' ')
          .toLowerCase()
          .includes(q),
      )
      .sort((a, b) => Number($('#rank').value) * (a.mean - b.mean))
    const low = Math.min(0, ...visible.map((r) => r.mean)),
      high = Math.max(0, ...visible.map((r) => r.mean))
    const x = (n) => (300 * (n - low)) / (high - low || 1)
    $('#chart').innerHTML =
      visible
        .map(
          (
            r,
          ) => `<section class="plotRow"><b>${esc(r.variant)}</b>　${r.display}${r.sd === null ? '' : ' ± ' + r.sd} <small>n = ${r.n}${r.duplicate ? ' · seed 重複' : ''}</small>
 <svg viewBox="0 0 302 14" width="100%" aria-hidden="true"><rect width="300" x="1" y="2" height="10" rx="2" fill="#edf1ff"/><rect x="${1 + Math.min(x(0), x(r.mean))}" y="2" height="10" width="${Math.abs(x(r.mean) - x(0))}" fill="${r.mean < 0 ? '#ab572d' : '#2545cb'}"/><path d="M${1 + x(0)} 0v14" stroke="#192e30"/></svg>
 <small>${esc([r.config, r.code, r.datasetVersion, r.environment].filter(Boolean).join(' · '))}</small><details><summary>実行とスコア</summary>${r.refs.map((v) => `<a href="experiments.html?${esc(new URLSearchParams({ study: s.study, run: v.run, revision: v.rev }))}">${esc(v.run)} · seed ${v.seed ?? '—'} · ${v.score}</a>`).join('<br>')}</details></section>`,
        )
        .join('') || '<p>該当する完了済みの実行はありません。</p>'
  }
  $('#rank').onchange = $('#match').oninput = draw
  draw()
}
