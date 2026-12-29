import { message } from 'ant-design-vue'

export function useClipboard() {
  async function copy(text) {
    try {
      await navigator.clipboard.writeText(text ?? '')
      message.success('已复制')
    } catch { message.warning('浏览器不允许访问剪贴板，请手动复制') }
  }
  return { copy }
}
