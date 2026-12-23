// Accept the text returned by alphaXiv lookup_paper and discover_papers.
// Only validated arXiv identifiers can leave the client for metadata lookup.
export function alphaCandidates(text) {
  if (typeof text !== 'string' || text.length > 150000)
    throw Error('alphaXiv の結果は 15 万文字以内で入力してください')
  const ids = new Map()
  const pattern =
    /(?:\[ID=|https:\/\/(?:www\.)?alphaxiv\.org\/(?:abs|overview)\/)(\d{4}\.\d{4,5}(?:v\d+)?|[a-z-]+(?:\.[a-z-]+)?\/\d{7}(?:v\d+)?)(?=[\]\s?#),]|$)/gi
  for (const m of text.matchAll(pattern)) {
    const identifier = m[1]
    if (ids.has(identifier)) continue
    const title =
      text
        .slice(m.index + m[0].length, m.index + m[0].length + 650)
        .match(/^\]\s*\*\*([^*]+)\*\*/)?.[1]
        .replace(/\s+/g, ' ')
        .trim() || ''
    ids.set(identifier, { identifier, title })
    if (ids.size === 50) break
  }
  return [...ids.values()]
}
