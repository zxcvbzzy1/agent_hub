<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { CheckOutlined, CloseOutlined, PlusOutlined, RightOutlined } from '@ant-design/icons-vue'
import ChatAttachments from './ChatAttachments.vue'
import KnowledgeScope from './knowledge/KnowledgeScope.vue'

const props = defineProps({
  items: { type: Array, default: () => [] }, targetKey: String, disabled: Boolean,
  active: { type: Boolean, default: true },
  mode: { type: String, default: 'react' }, fullAccess: Boolean, memoryEnabled: Boolean, saving: Boolean, workspacePath: { type: String, default: '' },
  knowledge: { type: Object, default: undefined },
  importing: Boolean, importProgress: { type: Number, default: 0 },
})
defineEmits(['upload', 'reuse', 'remove', 'retry', 'mode-change', 'access-change', 'memory-change', 'save-path', 'knowledge-change', 'import-drop', 'import-files', 'cancel-import'])
// “直接处理”是默认方式，选了“先做计划”才在“+”旁边显示标签。
const modes = [
  { value: 'react', label: '直接处理', hint: '边做边决定，需要时请其他智能体参与' },
  { value: 'plan', label: '先做计划', hint: '先列出步骤，再由各个智能体执行' },
]
// 对会话里所有带审批的工具有效。打开完全访问后，“+”旁边一直显示标签。
const accesses = [
  { value: false, label: '逐项询问', hint: '高危命令、部署、创建智能体等操作先由你确认' },
  { value: true, label: '完全访问', hint: '高危命令、创建智能体和会话都不再询问。设为“每次审批”的工具除外' },
]
const folderPicker = ref(null)
const workspaceOpen = ref(false)
const path = ref('')
watch(() => props.workspacePath, value => { path.value = value }, { immediate: true })
const locked = computed(() => props.disabled || props.saving || props.importing)
const workspaceName = computed(() => props.workspacePath.split(/[\\/]/).filter(Boolean).pop() || '自动创建')
const open = ref(false)
const trigger = ref(null)
const hint = computed(() => {
  const parts = []
  const uploading = props.items.filter(item => item.state === 'uploading').length
  const failed = props.items.filter(item => item.state === 'failed').length
  const deleted = props.items.filter(item => item.state === 'deleted').length
  if (uploading) parts.push(`${uploading} 个上传中`)
  if (failed) parts.push(`${failed} 个上传失败`)
  if (deleted) parts.push(`${deleted} 个已删除`)
  return parts.join(' · ')
})
watch(() => [props.targetKey, props.active], () => { open.value = false })
function escape(event) {
  if (event.key !== 'Escape' || !open.value) return
  open.value = false
  event.preventDefault()
  event.stopImmediatePropagation()
  trigger.value?.$el?.focus()
}
onMounted(() => document.addEventListener('keydown', escape, true))
onUnmounted(() => document.removeEventListener('keydown', escape, true))
</script>

<template>
  <div class="composer-extensions">
    <a-popover v-model:open="open" trigger="click" placement="topLeft" :auto-adjust-overflow="true" :overlay-inner-style="{ padding: '8px' }">
      <template #content>
        <div class="composer-extension-panel" aria-label="扩展操作">
          <section role="radiogroup" aria-label="执行方式">
            <div class="menu-title">执行方式</div>
            <button v-for="item in modes" :key="item.value" type="button" class="menu-row mode-row" role="radio" :class="{ active: mode === item.value }"
              :aria-checked="mode === item.value" :disabled="locked" @click="mode !== item.value && $emit('mode-change', item.value)">
              <span class="menu-main"><strong>{{ item.label }}</strong><small>{{ item.hint }}</small></span>
              <CheckOutlined v-if="mode === item.value" />
            </button>
          </section>
          <section role="radiogroup" aria-label="工具权限">
            <div class="menu-title">工具权限</div>
            <button v-for="item in accesses" :key="item.label" type="button" class="menu-row mode-row" role="radio" :class="{ active: fullAccess === item.value }"
              :aria-checked="fullAccess === item.value" :disabled="locked" @click="fullAccess !== item.value && $emit('access-change', item.value)">
              <span class="menu-main"><strong>{{ item.label }}</strong><small>{{ item.hint }}</small></span>
              <CheckOutlined v-if="fullAccess === item.value" />
            </button>
          </section>
          <section>
            <div class="menu-title">附件</div>
            <ChatAttachments :items="items" :target-key="targetKey" :disabled="disabled" :active="active"
              @picker-open="open = false" @upload="$emit('upload', $event)" @reuse="$emit('reuse', $event)"
              @remove="$emit('remove', $event)" @retry="$emit('retry', $event)" />
          </section>
          <section>
            <button type="button" class="menu-row" :aria-expanded="workspaceOpen" @click="workspaceOpen = !workspaceOpen">
              <span class="menu-main">工作目录</span>
              <small class="menu-value" :title="workspacePath">{{ importing ? `正在导入 ${importProgress}%` : workspaceName }}</small>
              <RightOutlined class="menu-arrow" :rotate="workspaceOpen ? 90 : 0" />
            </button>
            <div v-if="workspaceOpen" class="workspace-form">
              <a-input v-model:value="path" :disabled="locked" placeholder="已有目录的绝对路径，留空时自动创建" aria-label="工作目录" @press-enter="$emit('save-path', path)" />
              <small>路径在智能体服务所在的机器上。参与任务的智能体共用这个目录。</small>
              <a-button size="small" :disabled="locked || path.trim() === workspacePath" @click="$emit('save-path', path)">保存路径</a-button>
              <div class="directory-drop" role="button" tabindex="0" :aria-disabled="locked" @dragover.prevent @drop.prevent.stop="!locked && $emit('import-drop', $event.dataTransfer)" @click="!locked && folderPicker.click()" @keydown.enter="!locked && folderPicker.click()">
                {{ importing ? '正在导入目录…' : '拖入文件夹，或点击选择文件夹' }}
                <small>上传一份副本作为工作目录，保留目录结构。空文件夹不会上传。</small>
              </div>
              <input ref="folderPicker" hidden type="file" webkitdirectory multiple :disabled="locked" @change="$emit('import-files', $event.target.files); $event.target.value = ''" />
              <template v-if="importing"><a-progress :percent="importProgress" size="small" /><a-button size="small" @click="$emit('cancel-import')">取消导入</a-button></template>
            </div>
            <KnowledgeScope :key="targetKey" :scope="knowledge" :disabled="locked" @change="$emit('knowledge-change', $event)" @navigate="open = false" />
            <div class="menu-row memory-row">
              <span class="menu-main">写入长期记忆<small>关闭后仍会读取已有记忆；明确要求记住、更正或忘记时仍会修改。</small></span>
              <a-switch size="small" :checked="memoryEnabled" :disabled="locked" aria-label="写入长期记忆" @change="$emit('memory-change', $event)" />
            </div>
          </section>
        </div>
      </template>
      <a-button ref="trigger" class="extension-trigger" :disabled="disabled"
        :aria-expanded="open" aria-label="扩展操作" title="扩展操作">
        <PlusOutlined :rotate="open ? 45 : 0" />
        <span v-if="items.length" class="attachment-count">{{ items.length }}</span>
      </a-button>
    </a-popover>
    <button v-if="mode === 'plan'" type="button" class="plan-chip" :disabled="locked" title="改回直接处理" aria-label="取消先做计划，改回直接处理" @click="$emit('mode-change', 'react')">
      先做计划<CloseOutlined />
    </button>
    <button v-if="fullAccess" type="button" class="plan-chip access-chip" :disabled="locked" title="改回逐项询问" aria-label="关闭完全访问，改回逐项询问" @click="$emit('access-change', false)">
      完全访问<CloseOutlined />
    </button>
    <span v-if="hint" class="attachment-hint" role="status">{{ hint }}</span>
  </div>
</template>

<style scoped>
.composer-extensions { display: flex; align-items: center; gap: 8px; min-width: 0; }
.extension-trigger { display: inline-flex; align-items: center; justify-content: center; gap: 5px; min-width: 32px; padding: 0 8px; }
.attachment-count { color: var(--muted); font-size: 12px; }
.attachment-hint { color: var(--muted); font-size: 12px; overflow-wrap: anywhere; }
.plan-chip { display: inline-flex; align-items: center; gap: 8px; height: 32px; padding: 0 10px; border: 0; border-radius: var(--radius-sm); background: var(--accent-soft); color: var(--accent); font-size: 13px; font-weight: 600; white-space: nowrap; cursor: pointer; }
.access-chip { background: var(--warning-soft); color: var(--warning); }
.plan-chip :deep(.anticon) { font-size: 10px; }
.plan-chip:disabled, .menu-row:disabled { cursor: not-allowed; opacity: 0.6; }
.composer-extension-panel { width: 320px; max-width: calc(100vw - 48px); max-height: min(620px, 72vh); overflow-y: auto; color: var(--text); }
section + section { margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--line); }
small { color: var(--muted); font-size: 12px; font-weight: 400; overflow-wrap: anywhere; }
.menu-title { padding: 4px 8px; color: var(--muted); font-size: 12px; }
.menu-row { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 40px; padding: 6px 8px; border: 0; border-radius: var(--radius-sm); background: transparent; color: inherit; text-align: left; }
button.menu-row, .directory-drop { cursor: pointer; }
button.menu-row:hover:not(:disabled) { background: var(--hover); }
.mode-row.active, .mode-row.active:hover:not(:disabled) { background: var(--accent-soft); }
.menu-main { display: grid; flex: 1; min-width: 0; }
.menu-main strong { font-weight: 600; }
.menu-value { max-width: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.menu-arrow { color: var(--muted); font-size: 10px; }
.workspace-form { display: grid; justify-items: start; gap: 8px; padding: 4px 8px 12px; }
.workspace-form > .directory-drop, .workspace-form > :deep(.ant-progress) { width: 100%; }
.directory-drop { display: grid; gap: 4px; padding: 12px; border: 1px dashed var(--line-strong); border-radius: var(--radius-sm); background: var(--panel-soft); font-size: 13px; }
.directory-drop:hover { border-color: var(--accent); }
.plan-chip:focus-visible, .menu-row:focus-visible, .directory-drop:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.composer-extension-panel :deep(.chat-attachments) { margin: 0; padding: 2px 8px 8px; }
.composer-extension-panel :deep(.big-box) { grid-template-columns: minmax(0, 1fr); margin-top: 0; }
.composer-extension-panel :deep(.draft-file) { flex-wrap: wrap; gap: 6px; font-size: 12px; }
.composer-extension-panel :deep(.file-name) { flex-basis: 100px; }
</style>
