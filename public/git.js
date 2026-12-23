import { $, date as formatDate, api as call, base, esc, id, request, say } from './source.js'
const api = (op, params = {}) => request('git', { op, ...params })
const date = (d) => formatDate(d, true)
const labels = {
  equal: '一致',
  new: '初回の差分',
  pull: 'Overleaf Cloud → Cairn',
  push: 'Cairn → Overleaf Cloud',
  merge: '統合候補',
  conflict: '競合',
  blocked: '対象外',
}
const sides = {
  local: 'Cairn',
  remote: 'Overleaf Cloud',
  base: '前回の共通版',
  merge: '統合候補',
  target: '反映後',
}
const link = (uid) => `<a href="./?detail=${uid}">原稿を開く ↗</a>`
const options = (a) => a.map((v) => `<option>${esc(v)}</option>`).join('')
const desc = (v) => (v ? `${v.size.toLocaleString()} B · ${v.hash.slice(0, 10)}` : 'なし')
let state,
  scan,
  plan,
  paper,
  active = false
const selection = $('#selection'),
  review = $('#review')
function history() {
  const el = $('#history')
  el.hidden = !state.recent.length
  el.innerHTML =
    '<h2>同期履歴</h2>' +
    state.recent
      .map(
        (r) =>
          `<p>${date(r.date)} · ${r.phase === 'verified' ? `インポート ${r.pull} 件 / 送信 ${r.push} 件 / 保留 ${r.pending} 件 · ${r.tip.slice(0, 12)}` : '保留を解除'}
    ${r.copy ? `<br>元の原稿　${link(r.id)}　インポート先　${link(r.copy)}` : ''}</p>`,
      )
      .join('')
}
async function refresh() {
  state = await api('status')
  paper = (await call('?refresh')).find((p) => p.id === id)
  if (!paper) throw Error('原稿が見つかりません')
  $('#back').href = './?detail=' + id
  $('h1').textContent = paper.name
  selection.hidden = review.hidden = true
  const job = state.operation
  const watch = state.check
  $('#link').innerHTML =
    `<div class="flex"><h2>${state.enabled ? '連携済み · ' + state.branch + ' · ' + state.count + ' ファイル' : '未連携'}</h2>
    ${state.last ? `<small>最終照合　${date(state.last.date)}</small>` : ''}</div>
    ${paper.cloud ? `<p><a href="${esc(paper.cloud)}" target="_blank" rel="noreferrer">${esc(paper.cloud)} ↗</a></p>` : '<p>原稿の詳細で Overleaf Cloud のプロジェクト URL を保存してください。</p>'}
    ${
      job
        ? `<p class="box">同期の確認待ち · ${date(job.started)}<br>${esc(job.name)}
    ${job.copy ? `<br>${link(job.copy)}　<a href="api/${job.copy}/latest.pdf" target="_blank">PDF ↗</a>` : ''}</p>
    <p>${job.phase === 'switch' ? '元の原稿を残し、今後はインポート先で同期します。履歴・メモ・権限・実験との関連付けは元の原稿に残ります。' : 'Overleaf Cloud と原稿を再照合します。自動再送はしません。'}</p>
    <div class="actions"><button id="resumeJob" class="primary">${job.phase === 'switch' ? 'インポート先に切り替える' : '結果を照合'}</button><button id="abandon">保留を解除</button></div>`
        : `<p class="note">手動で比較し、承認したファイルだけを同期します。Overleaf Cloud の全ソースを NixOS に取得します。インポート時は別の原稿を作成します。</p>
    ${paper.proposal ? '<p class="error">承認待ちの修正案を先に確認してください。</p>' : ''}
    <div class="actions">${paper.cloud && !paper.proposal ? '<button class="primary" id="compare">Overleaf Cloud と比較</button>' : ''}
    ${state.enabled ? '<button id="disconnect">連携を解除</button>' : ''}</div>`
    }`
  if (state.enabled && !job) {
    $('#link').insertAdjacentHTML(
      'beforeend',
      `<div class="actions"><button id="check">変更を確認</button><small>約30分ごとに自動確認 · 反映には承認が必要です</small></div>
      <p>${watch ? date(watch.checked) + ' · Cairn 側 ' + watch.local + ' ファイル変更 · Overleaf Cloud ' + (watch.remote === null ? '接続失敗' : watch.remote ? '更新あり' : '変更なし') : '初回の確認待ち'}</p>`,
    )
  }
  history()
  window.scrollTo(0, 0)
}
function choose(row) {
  if (!['conflict', 'new', 'merge'].includes(row.kind)) return ''
  return `<select class="use" aria-label="${esc(row.path)} の解決方法">
    <option value="">反映する内容を選択</option>
    ${row.merge ? '<option value="merge">統合候補を使う</option>' : ''}
    ${row.local || row.selected ? `<option value="local">${row.local ? 'Cairn を採用' : 'Overleaf Cloud からも削除'}</option>` : ''}
    ${row.remote || row.selected ? `<option value="remote">${row.remote ? 'Overleaf Cloud を採用' : 'Cairn 側も削除'}</option>` : ''}
    <option value="manual">解決内容を入力</option><option value="skip">今回は保留</option></select>`
}
function showScan() {
  const rows = scan.rows
  const folders = [
    ...new Set(
      rows.flatMap((r) =>
        r.path
          .split('/')
          .slice(0, -1)
          .map(
            (_, i) =>
              r.path
                .split('/')
                .slice(0, i + 1)
                .join('/') + '/',
          ),
      ),
    ),
  ]
  const changed = rows.filter((r) => r.selected && r.kind !== 'equal').length
  selection.innerHTML = `<h2>同期するファイル</h2>
    <p class="note">${scan.branch} · ${scan.tip.slice(0, 12)}　比較期限 ${date(scan.expires)}</p>
    <p>選択済みの差分 ${changed} 件 · 未選択 ${rows.filter((r) => !r.selected && r.kind !== 'blocked').length} 件</p>
    <p class="note">チェックを外すと同期対象から外れます。ファイルは両方に残ります。フォルダ内に今後追加されるファイルは自動選択しません。</p>
    <div class="pair"><label>メインファイル<select id="main">${options(scan.options.mains)}</select></label>
    <label>コンパイラ<select id="compiler">${options(['pdflatex', 'lualatex', 'xelatex', 'platex'])}</select></label></div>
    <div class="actions"><button id="all">すべて選択</button><button id="clear">選択を解除</button>
    <button id="deps">関連ファイルを選択</button>
    ${folders.length ? `<select id="folder" aria-label="フォルダを追加"><option value="">フォルダを追加…</option>${options(folders)}</select>` : ''}</div>
    <p class="note" id="depNote"></p>
    <div class="files">${rows
      .map(
        (r, i) => `<div class="file" data-row="${i}">
      <div class="flex"><label class="check"><input type="checkbox" class="pick" ${r.selected ? 'checked' : ''} ${r.kind === 'blocked' ? 'disabled' : ''}>
      <span>${esc(r.path)}${r.script ? ' · ビルド設定' : ''}</span></label>
      <span class="badge ${r.kind}">${labels[r.kind]}</span>${choose(r)}</div>
      <textarea hidden rows="8" aria-label="解決した内容" placeholder="UTF-8 テキストを入力"></textarea>
      ${
        r.kind === 'blocked'
          ? '<small>機密情報・作業用ファイル・生成物は同期できません。</small>'
          : `<details data-index="${i}"><summary>Cairn　${desc(r.local)}　／　Overleaf Cloud　${desc(r.remote)}</summary><div></div></details>`
      }
    </div>`,
      )
      .join('')}</div>
    <label>同期方向<select id="direction"><option value="both">両方向</option><option value="pull">インポートのみ</option><option value="push">送信のみ</option></select></label>
    <div class="controls flex"><b id="count"></b><div class="actions"><button id="cancel">キャンセル</button><button class="primary" id="prepare">変更を確認</button></div></div>`
  $('#main').value = scan.options.main || ''
  $('#compiler').value = scan.options.compiler
  selection.hidden = false
  review.hidden = true
  count()
  selection.scrollIntoView()
}
function picked() {
  return [...selection.querySelectorAll('.pick:checked')].map((el) => {
    const file = el.closest('.file')
    const { path } = scan.rows[+file.dataset.row]
    const use = file.querySelector('.use')?.value
    return { path, use, text: use === 'manual' ? file.querySelector('textarea').value : undefined }
  })
}
function count() {
  $('#count').textContent = selection.querySelectorAll('.pick:checked').length + ' 件選択'
}
function mark(test, checked = true) {
  selection.querySelectorAll('.file').forEach((el, i) => {
    const box = el.querySelector('.pick')
    if (!box.disabled && test(scan.rows[i].path)) box.checked = checked
  })
  count()
}
selection.onchange = (e) => {
  if (e.target.id === 'folder') {
    const folder = e.target.value
    if (folder) mark((p) => p.startsWith(folder))
    e.target.value = ''
  }
  if (e.target.classList.contains('use')) {
    const file = e.target.closest('.file')
    file.querySelector('textarea').hidden = e.target.value !== 'manual'
    file.querySelector('.pick').checked = true
  }
  count()
}
function watchDiff(e) {
  const el = e.target
  if (!el.open || !el.dataset.index || el.dataset.loaded) return
  const row = scan.rows[+el.dataset.index]
  const box = el.querySelector('div')
  box.textContent = '差分を取得しています…'
  api('diff', { key: scan.key, path: row.path })
    .then(({ diff, text }) => {
      el.dataset.loaded = '1'
      box.innerHTML =
        ['base', 'local', 'remote', 'merge', 'target']
          .filter((k) => Object.hasOwn(text, k) && (row[k] || k === 'target'))
          .map((k) => {
            const entry =
              k === 'target' ? plan?.actions.find((a) => a.path === row.path)?.target : row[k]
            return `<details><summary>${sides[k]} · ${desc(entry)}</summary><small>${entry?.hash || ''}</small>
        <pre>${esc(text[k] ?? (entry ? 'バイナリまたは大きなファイル' : '削除'))}</pre></details>`
          })
          .join('') +
        (diff
          ? '<pre>' +
            diff
              .split('\n')
              .map(
                (line) =>
                  `<span class="${line.startsWith('+') ? 'plus' : line.startsWith('-') ? 'minus' : ''}">${esc(line)}</span>`,
              )
              .join('\n') +
            '</pre>'
          : '<small>本文の差分を表示できません。サイズと SHA-256 を確認してください。</small>')
    })
    .catch((err) => (box.textContent = err.message))
}
selection.addEventListener('toggle', watchDiff, true)
review.addEventListener('toggle', watchDiff, true)

function showPlan() {
  const changes = plan.actions
  const rowIndex = new Map(scan.rows.map((row, i) => [row.path, i]))
  const groups = [
    ['pull', 'Overleaf Cloud → Cairn', 'local'],
    ['push', 'Cairn → Overleaf Cloud', 'remote'],
  ]
  const sending = changes.some((c) => c.push)
  const scripts = changes.some((c) => c.script)
  review.innerHTML = `<h2>反映前の確認</h2>
    <p><a href="${esc(plan.cloud)}" target="_blank" rel="noreferrer">${esc(plan.cloud)} ↗</a><br>
    ${plan.branch} · ${plan.tip.slice(0, 12)} · ${plan.count} ファイル · ${esc(plan.main)} / ${plan.compiler}</p>
    ${groups
      .map(([direction, name, side]) => {
        const list = changes.filter((c) => c[direction])
        if (!list.length) return ''
        return `<h3>${name} · ${list.length} 件</h3>
        ${list.map((c) => `<details data-index="${rowIndex.get(c.path)}"><summary>${c.delete ? '削除' : c.script ? 'ビルド設定' : '変更'} · ${esc(c.path)}　${desc(c.target)}</summary><div></div></details>`).join('')}
        <div class="actions">${['before', 'after'].map((which) => `<a class="btn" target="_blank" rel="noopener" href="${base}git-${plan.key}-${side}-${which}.pdf">${which === 'before' ? '変更前' : '変更後'}の PDF ↗</a>`).join('')}</div>`
      })
      .join('')}
    ${changes.length ? '<p class="note">PDF は NixOS で生成したプレビューです。独自の latexmk 設定は読み込まないため、Overleaf Cloud と異なる場合があります。</p>' : '<p>ファイルの書き換えはありません。同期対象と共通版だけを保存します。</p>'}
    ${[
      ['保留', plan.pending],
      ['同期対象から除外', plan.removed],
      ['同期対象', plan.selected],
    ]
      .map(([title, paths]) =>
        paths.length
          ? `<details><summary>${title} · ${paths.length} 件</summary><ul>${paths.map((p) => '<li>' + esc(p) + '</li>').join('')}</ul></details>`
          : '',
      )
      .join('')}
    ${sending ? '<p class="box danger">Overleaf Cloud へ送信します。未解決のコメントと変更履歴を Overleaf Cloud で確認し、必要なら版にラベルを付けてください。コミット名義は Cairn &lt;cairn@localhost&gt; です。</p>' : ''}
    ${changes.some((c) => c.pull) ? '<p>インポート内容は別原稿に保存します。元の原稿を残し、内容の照合後に切り替えます。</p>' : ''}
    ${changes
      .filter((c) => c.delete)
      .map(
        (c, i) =>
          `<label class="check error"><input type="checkbox" class="delete" value="${i}">${c.push ? 'Overleaf Cloud' : 'Cairn のコピー'}から ${esc(c.path)} を削除する</label>`,
      )
      .join('')}
    ${scripts ? '<label class="check"><input type="checkbox" id="scripts">ビルド設定を確認して実行を許可します</label>' : ''}
    <label class="check"><input type="checkbox" id="confirm">対象と差分を確認しました${sending ? '。Overleaf Cloud への送信を承認します' : ''}</label>
    <div class="actions"><button id="backToFiles">選び直す</button>
    <button class="primary" id="approve">${sending ? '承認して Overleaf Cloud に送信' : changes.length ? '承認してインポート' : '同期設定を保存'}</button></div>`
  selection.hidden = true
  review.hidden = false
  review.scrollIntoView()
}
async function handle(action) {
  const job = state.operation
  switch (action) {
    case 'check':
      await api('check')
      await refresh()
      say('変更を確認しました。')
      break
    case 'compare':
      say('Overleaf Cloud と Cairn のファイルを照合しています…')
      scan = await api('compare')
      plan = null
      showScan()
      say('比較が完了しました。変更はまだ反映されていません。')
      break
    case 'clear':
      mark(() => true, false)
      break
    case 'all':
      mark(() => true)
      break
    case 'deps': {
      const result = await api('dependencies', { key: scan.key, main: $('#main').value })
      const paths = new Set(result.paths)
      mark((p) => paths.has(p))
      $('#depNote').textContent =
        '静的に検出した候補です。図表や独自設定も確認してください。' +
        (result.missing.length ? ' 未解決　' + result.missing.join('・') : '')
      break
    }
    case 'cancel':
      await api('cancel', { revision: state.revision })
      await refresh()
      say('変更を反映せず比較を終了しました。')
      break
    case 'prepare': {
      const choices = picked()
      if (!choices.length) throw Error('同期対象を選択してください')
      const missing = choices.find((c) => c.use === '')
      if (missing) throw Error(missing.path + ' の反映方法を選択してください')
      say('変更を確認しています。差分がある場合は PDF を生成します…')
      $('#status').scrollIntoView()
      plan = await api('plan', {
        key: scan.key,
        choices,
        direction: $('#direction').value,
        main: $('#main').value,
        compiler: $('#compiler').value,
      })
      showPlan()
      say('反映内容を確認してください。')
      break
    }
    case 'backToFiles':
      review.hidden = true
      selection.hidden = false
      selection.scrollIntoView()
      break
    case 'approve': {
      const deletes = plan.actions.filter((c) => c.delete).map((c) => c.path)
      const scripts = $('#scripts')?.checked
      if (
        !$('#confirm').checked ||
        scripts === false ||
        review.querySelector('.delete:not(:checked)')
      ) {
        say('確認欄をチェックしてください', true)
        $('#status').scrollIntoView()
        return
      }
      say('承認した内容を再照合しています…')
      $('#status').scrollIntoView()
      const result = await api('approve', {
        key: plan.key,
        confirm: true,
        cloud: plan.cloud,
        scripts,
        deletes,
      })
      await refresh()
      say(
        result.phase === 'verified'
          ? '同期設定と共通版を保存しました。'
          : '同期状況を確認してください。',
      )
      break
    }
    case 'disconnect':
      if (confirm('同期を解除します。両方の原稿と履歴は残ります。')) {
        await api('disconnect', { revision: state.revision, cloud: state.cloud })
        await refresh()
        say('連携を解除しました。')
      }
      break
    case 'abandon':
      if (
        confirm(
          '保留を解除して前回の共通版に戻ります。すでに送信した内容や作成した原稿は元に戻りません。',
        )
      ) {
        await api('abandon', { key: job.key })
        await refresh()
        say('再比較してください。')
      }
      break
    case 'resumeJob': {
      const result = await api(job.phase === 'switch' ? 'switch' : 'recover', { key: job.key })
      if (result.phase === 'verified' && result.copy)
        location.assign('git.html?project=' + result.copy)
      else {
        await refresh()
        say('照合が完了しました。')
      }
      break
    }
  }
}
document.addEventListener('click', async (e) => {
  const button = e.target.closest('button')
  if (!button || active) return
  active = true
  const controls = [
    ...document.querySelectorAll(
      'button:enabled,select:enabled,input:enabled:not(.pick),textarea:enabled',
    ),
  ]
  controls.forEach((el) => (el.disabled = true))
  selection.inert = true
  try {
    await handle(button.id)
  } catch (err) {
    if (['approve', 'resumeJob'].includes(button.id)) await refresh().catch(() => {})
    say(err.message, true)
    $('#status').scrollIntoView()
  } finally {
    controls.forEach((el) => (el.disabled = false))
    selection.inert = false
    active = false
  }
})
refresh()
  .then(() => say(''))
  .catch((err) => say(err.message, true))
