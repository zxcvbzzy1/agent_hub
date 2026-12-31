// 登录信息的唯一读写位置。HTTP 请求和事件流都从这里取令牌。
const STORAGE_KEY = 'agent-im-auth'

export function readSession() {
  try {
    return JSON.parse(localStorage.getItem(STORAGE_KEY) || 'null')
  } catch {
    return null
  }
}

export function writeSession(session) {
  if (session) localStorage.setItem(STORAGE_KEY, JSON.stringify(session))
  else localStorage.removeItem(STORAGE_KEY)
}

export function sessionToken() { return readSession()?.token || '' }

export function redirectToLogin() {
  writeSession(null)
  if (window.location.pathname.startsWith('/login')) return
  window.location.href = `/login?redirect=${encodeURIComponent(window.location.pathname)}`
}
