const CONTEXT = 3

export function diffRows(before, after) {
  const left = String(before ?? '').split('\n')
  const right = String(after ?? '').split('\n')
  return Array.from({ length: Math.max(left.length, right.length) }, (_, index) => ({
    index: index + 1, before: left[index] ?? '', after: right[index] ?? '',
    changed: (left[index] ?? '') !== (right[index] ?? ''),
  }))
}

/** 把行分段，离改动较远的连续行折叠起来。expanded 是用户展开过的分段。 */
export function diffSegments(rows, expanded) {
  const visible = rows.map(() => false)
  rows.forEach((row, index) => {
    if (row.changed) visible.fill(true, Math.max(0, index - CONTEXT), index + CONTEXT + 1)
  })
  const segments = []
  for (let start = 0, end; start < rows.length; start = end) {
    end = start + 1
    while (end < rows.length && visible[end] === visible[start]) end++
    const id = `rows-${start}`
    segments.push({ id, rows: rows.slice(start, end), collapsed: !visible[start] && !expanded.has(id) })
  }
  return segments
}
