// PDF canvases have an opaque white background. Match by position, not by text.
export function markChanges(before, after) {
  let count = 0
  for (let i = 0; i < before.length; i += 4) {
    const dr = before[i] - after[i],
      dg = before[i + 1] - after[i + 1],
      db = before[i + 2] - after[i + 2]
    if (Math.max(Math.abs(dr), Math.abs(dg), Math.abs(db)) < 24) {
      // Fade unchanged ink so colored marks remain visible even in dense figures.
      const grey = 104 + 0.59 * (after[i] * 0.3 + after[i + 1] * 0.6 + after[i + 2] * 0.1)
      after[i] = after[i + 1] = after[i + 2] = grey
      continue
    }
    count++
    const added = dr * 0.3 + dg * 0.6 + db * 0.1 > 0
    after[i] = added ? 0 : 207
    after[i + 1] = added ? 131 : 51
    after[i + 2] = added ? 114 : 45
  }
  return count
}
