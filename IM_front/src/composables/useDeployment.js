import { inject, reactive } from 'vue'
import { message } from 'ant-design-vue'
import { deploymentApi } from '@/api/im'
import { CHAT_PAGE } from '@/composables/useChatPage'
import { saveBlob } from '@/utils/download'

/** 部署卡片的状态和操作。心跳由聊天页统一发送，卡片滚出屏幕后也不会中断。 */
export function useDeployment(props) {
  const page = inject(CHAT_PAGE, null)
  const id = props.artifact.deployment_id
  const initial = { status: props.artifact.status || 'stopped', url: props.artifact.url || '', port: props.artifact.port || '',
    error: props.artifact.error || '' }
  const state = page && id ? page.deployment(id, initial) : reactive(initial)

  async function stop() {
    try {
      await deploymentApi.stop(id)
      state.status = 'stopped'
      message.success('端口已关闭')
    } catch { /* 请求层已经提示错误。 */ }
  }
  async function restart() {
    try {
      const { item } = await deploymentApi.restart(id)
      Object.assign(state, { status: item.status, url: item.url, port: item.port, error: item.error })
      if (item.status === 'running') message.success('部署已重新启动')
      else message.error(item.error || '部署启动失败')
    } catch { /* 请求层已经提示错误。 */ }
  }
  async function download() {
    try {
      saveBlob(await deploymentApi.download(id), `${(props.artifact.title || 'deploy').replace(/\s+/g, '_')}.zip`)
    } catch { /* 请求层已经提示错误。 */ }
  }
  return { state, stop, restart, download }
}
