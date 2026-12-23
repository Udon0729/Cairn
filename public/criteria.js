export const stages = {
  initial: '初回投稿',
  revision: '査読後修正',
  final: 'Camera Ready',
  rebuttal: '査読への回答',
}
export const criteria = {
  pages: { name: 'ページ上限（PDF 全体）', unit: 'ページ', mode: 'auto' },
  body: { name: 'ページ上限（参考文献などを除外）', unit: 'ページ' },
  sizeMB: { name: 'PDF 容量（1 MB = 1,000,000 bytes）', unit: 'MB', mode: 'auto' },
  sizeMiB: { name: 'PDF 容量（1 MiB = 1,048,576 bytes）', unit: 'MiB', mode: 'auto' },
  paper: { name: '用紙サイズ（全ページ）', choices: { a4: 'A4', letter: 'US Letter' }, mode: 'auto' },
  embedded: { name: 'フォントの埋め込み', choices: { all: '全フォント必須' }, mode: 'auto' },
  anonymous: {
    name: '匿名化',
    choices: { required: '匿名必須', identified: '著者記載必須' },
    mode: 'assist',
  },
  acknowledgments: {
    name: '謝辞',
    choices: { forbidden: '記載禁止', allowed: '記載可', required: '記載必須' },
  },
  appendix: {
    name: '付録',
    choices: { forbidden: '添付禁止', allowed: '添付可', separate: '別ファイルのみ' },
  },
  columns: { name: '段組み', choices: { one: '1 段', two: '2 段' } },
  font: { name: '本文フォントサイズ', unit: 'pt' },
  abstract: { name: '抄録の語数上限', unit: '語' },
  custom: { name: 'その他の条件' },
}
export function scope(p) {
  return [p.venue, p.year, p.track, stages[p.stage]].join(' / ')
}
export function label(p) {
  return scope(p) + ' · v' + p.rev
}
export function describe(rule) {
  const c = criteria[rule.kind]
  return c.name + '　' + (c.choices?.[rule.value] ?? rule.value + (c.unit ? ' ' + c.unit : ''))
}
export function scopeKey(p) {
  return JSON.stringify(
    [p.venue, p.year, p.track, p.stage].map((v) =>
      String(v).normalize('NFKC').toLowerCase().replace(/\s+/g, ' '),
    ),
  )
}
