<script setup>
import { computed, onMounted, ref } from 'vue'
import { useAgentStore } from '@/stores/agents'
import { FIXED_TOOLS, toolLabel } from '@/utils/toolNames'

// 每个工具要不要审批。“不审批”是白名单，“每次审批”是黑名单，按规则时由工具自己判断。
const props = defineProps({ rules: { type: Object, required: true }, disabled: Boolean })
defineEmits(['change'])
const agents = useAgentStore()
const failed = ref(false)
const choices = [{ value: 'allow', label: '不审批' }, { value: '', label: '按规则' }, { value: 'ask', label: '每次审批' }]
// 执行命令、读写文件和部署自带审批规则，放在前面。
const REVIEWED = ['bash', 'file', 'deploy']
const order = name => (REVIEWED.indexOf(name) + 1) || REVIEWED.length + 1
const tools = computed(() => agents.tools.filter(tool => !FIXED_TOOLS.includes(tool.name))
  .sort((a, b) => order(a.name) - order(b.name)).map(tool => ({ name: tool.name, label: toolLabel(tool.name), rule: props.rules[tool.name] || '' })))

function load() {
  failed.value = false
  agents.fetchTools().catch(() => { failed.value = true })
}
onMounted(load)
</script>

<template>
  <section class="tool-rules">
    <h3>工具的审批</h3>
    <p>“不审批”始终直接执行。“每次审批”每次都先问你，打开完全访问也一样。“按规则”只在高危命令、部署等情况下询问。</p>
    <div v-if="failed" class="tool-rules-failed">没有读取成功。<a-button size="small" @click="load">重试</a-button></div>
    <ul v-else>
      <li v-for="tool in tools" :key="tool.name">
        <strong>{{ tool.label }}</strong>
        <a-segmented size="small" :value="tool.rule" :options="choices" :disabled="disabled" :aria-label="`${tool.label}的审批`" @change="rule => $emit('change', { [tool.name]: rule })" />
      </li>
    </ul>
  </section>
</template>

<style scoped>
.tool-rules { margin-top: 18px; }
h3 { margin: 0; font-size: 14px; font-weight: 600; }
p { margin: 2px 0 8px; color: var(--muted); font-size: 12px; }
ul, .tool-rules-failed { margin: 0; border: 1px solid var(--line); border-radius: var(--radius-md); }
ul { padding: 0; list-style: none; }
.tool-rules-failed { padding: 12px 14px; color: var(--muted); font-size: 12px; }
li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 6px 12px; padding: 8px 14px; }
li + li { border-top: 1px solid var(--line); }
strong { font-weight: 500; }
</style>
