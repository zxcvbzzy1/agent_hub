/** 把 from 位置的来源移到 to 位置，返回新的列表。 */
export function moveSource(items, from, to) {
  if (from === to || !items[from] || to < 0 || to >= items.length) return items
  const result = [...items]
  result.splice(to, 0, ...result.splice(from, 1))
  return result
}

/**
 * 每次都变化的来源排在基本不变的来源前面时，后者用不上模型服务的缓存。
 * 返回受影响的来源编号，关闭的来源不发送，所以不计算。
 */
export function uncachedSources(items) {
  const enabled = items.filter(item => item.enabled)
  const changing = enabled.findIndex(item => !item.stable)
  return changing < 0 ? [] : enabled.slice(changing).filter(item => item.stable).map(item => item.provider_id)
}

export const layoutChoices = items => items.map(({ provider_id, enabled }) => ({ provider_id, enabled }))
export const sameLayout = (a, b) => JSON.stringify(layoutChoices(a)) === JSON.stringify(layoutChoices(b))

/** 打开了但是这一次没有内容的来源。 */
export function emptySources(layout, sections) {
  const sent = new Set(sections.map(section => section.provider_id))
  return layout.filter(item => item.enabled && !sent.has(item.provider_id)).map(item => item.provider_id)
}
