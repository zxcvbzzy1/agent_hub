export function captureTimelineAnchor(items, offset) {
  const item = items.find(item => item.end > offset)
  return item ? { key: item.key, within: offset - item.start } : null
}

export function resolveTimelineAnchor(anchor, items) {
  const item = anchor && items.find(item => item.key === anchor.key)
  return item ? item.start + anchor.within : null
}
