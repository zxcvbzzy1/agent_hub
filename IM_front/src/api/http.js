import axios from 'axios'
import { message } from 'ant-design-vue'
import { redirectToLogin, sessionToken } from '@/utils/session'

export const API_BASE_URL = import.meta.env.VITE_IM_API_BASE_URL || ''

const http = axios.create({ baseURL: API_BASE_URL, timeout: 20000 })

http.interceptors.request.use((config) => {
  const token = sessionToken()
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

async function errorDetail(error) {
  const data = error?.response?.data
  if (!(data instanceof Blob)) return data?.detail
  try { return JSON.parse(await data.text()).detail } catch { return '' }
}

http.interceptors.response.use(
  (response) => response.data,
  async (error) => {
    if (axios.isCancel(error)) return Promise.reject(error)
    const detail = await errorDetail(error) || error?.message || '请求失败'
    if (error?.response?.status === 401) redirectToLogin()
    if (!error.config?.silent) message.error(typeof detail === 'string' ? detail : JSON.stringify(detail))
    return Promise.reject(error)
  },
)

export default http
