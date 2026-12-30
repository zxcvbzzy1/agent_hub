// 旧版本把事件和续传位置存在浏览器里，现在不再使用，启动时删掉，免得一直占用空间。
const DATABASE = 'agent-im-events-v3'
const CURSOR_PREFIX = 'agent-im-stream-v3:'

export function removeLegacyEventCache({ database = globalThis.indexedDB, storage = globalThis.localStorage } = {}) {
  try {
    database?.deleteDatabase(DATABASE)
    for (const key of Object.keys(storage || {})) {
      if (key.startsWith(CURSOR_PREFIX)) storage.removeItem(key)
    }
  } catch { /* 浏览器禁用存储时没有东西可删。 */ }
}
