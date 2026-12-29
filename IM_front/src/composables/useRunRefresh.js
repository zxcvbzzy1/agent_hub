import { onUnmounted } from 'vue'
import { isActive } from '@/utils/runs'

const INTERVAL = 5000

/** 实时连接断开期间，定时读取进行中的任务。任务在这时结束也能看到回复。 */
export function useRunRefresh(chat) {
  const timer = setInterval(async () => {
    const run = chat.run
    if (chat.streamStatus === 'connected' || !isActive(run) || document.visibilityState !== 'visible') return
    try {
      await chat.refreshRun(run.run_id)
      if (!isActive(chat.runs[run.run_id])) await chat.refresh()
    } catch { /* 网络还没有恢复，下一次再试。 */ }
  }, INTERVAL)
  onUnmounted(() => clearInterval(timer))
}
