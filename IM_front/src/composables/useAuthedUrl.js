import { ref, watch } from 'vue'
import http, { API_BASE_URL } from '@/api/http'

// 图片接口需要登录，<img> 不能带请求头，所以先读取内容再生成本地地址。
// 头像会重复出现，按地址缓存；换图片时地址不同，不需要主动失效。
const MAX_ENTRIES = 200
const cache = new Map()

function isOwnApi(url) { return url.startsWith(`${API_BASE_URL}/api/im/`) || url.startsWith('/api/im/') }

function load(url) {
  if (!cache.has(url)) {
    const path = url.startsWith('/') ? url : url.slice(API_BASE_URL.length)
    const entry = http.get(path, { responseType: 'blob', timeout: 60000, silent: true }).then(blob => URL.createObjectURL(blob))
    entry.catch(() => cache.delete(url))
    cache.set(url, entry)
    if (cache.size > MAX_ENTRIES) evict()
  }
  return cache.get(url)
}

function evict() {
  const [oldest, entry] = cache.entries().next().value
  cache.delete(oldest)
  entry.then(URL.revokeObjectURL, () => {})
}

export function clearAuthedUrls() { while (cache.size) evict() }

/** 返回可以直接显示的地址。其他网站的图片原样返回。 */
export function useAuthedUrl(source) {
  const url = ref('')
  const failed = ref(false)
  watch(source, async value => {
    url.value = ''
    failed.value = false
    if (!value) return
    if (!isOwnApi(value)) { url.value = value; return }
    try {
      const loaded = await load(value)
      if (source() === value) url.value = loaded
    } catch { if (source() === value) failed.value = true }
  }, { immediate: true })
  return { url, failed }
}
