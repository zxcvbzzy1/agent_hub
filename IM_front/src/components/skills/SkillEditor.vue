<script setup>
import { computed } from 'vue'
import { BookOutlined, CopyOutlined, DeleteOutlined, FileTextOutlined, PlusOutlined, SaveOutlined, TagsOutlined } from '@ant-design/icons-vue'

// form 由父组件持有。内置技能只能查看和复制。
const form = defineModel('form', { type: Object, required: true })
const props = defineProps({ creating: Boolean, loading: Boolean, busy: Boolean })
defineEmits(['save', 'copy', 'remove'])
const readonly = computed(() => Boolean(form.value.builtin) && !props.creating)
const mode = computed(() => props.creating ? '新建草稿' : readonly.value ? '内置技能 · 只读' : '正在编辑')
const summary = computed(() => {
  if (props.creating) return '创建一个可以重复使用的能力'
  return readonly.value ? '复制后可以修改自己的那一份' : form.value.description || '维护技能的名称、标签与正文'
})
</script>

<template>
  <main class="skills-editor">
    <div class="skills-editor-head">
      <div class="skills-editor-title">
        <div class="skills-title-icon"><PlusOutlined v-if="creating" /><BookOutlined v-else /></div>
        <div class="skills-title-copy">
          <div class="skills-editor-kicker"><span class="status-dot"></span>{{ mode }}</div>
          <h2>{{ creating ? '新建技能' : form.name || '编辑技能' }}</h2>
          <p>{{ summary }}</p>
        </div>
      </div>
      <a-space>
        <a-button v-if="!creating" :loading="busy" @click="$emit('copy')"><template #icon><CopyOutlined /></template>复制一份</a-button>
        <a-button v-if="!readonly" type="primary" class="skills-save-button" :loading="busy" @click="$emit('save')"><template #icon><SaveOutlined /></template>保存</a-button>
        <a-popconfirm v-if="!creating && !readonly" title="确认删除这个技能？删除后不能恢复。" ok-text="删除" cancel-text="取消" ok-type="danger" @confirm="$emit('remove')">
          <a-button danger :disabled="busy"><template #icon><DeleteOutlined /></template>删除</a-button>
        </a-popconfirm>
      </a-space>
    </div>

    <div class="skills-form">
      <div class="skills-form-panel">
        <div class="form-panel-head">
          <div class="form-panel-title">
            <FileTextOutlined />
            <div><strong>{{ creating ? '基础信息' : '技能配置' }}</strong><span v-if="!creating" class="skill-id-badge"><code>{{ form.id }}</code></span></div>
          </div>
          <span class="form-panel-chip">{{ creating ? '草稿' : readonly ? '内置' : '已保存' }}</span>
        </div>
        <a-spin :spinning="loading">
          <div class="form-grid">
            <div class="form-field">
              <label class="form-label" for="skill-name">技能名称 <span class="form-required">*</span></label>
              <a-input id="skill-name" v-model:value="form.name" placeholder="如 send_email、search_web" size="large" allow-clear :disabled="readonly" />
            </div>
            <div class="form-field">
              <label class="form-label" for="skill-description">描述</label>
              <a-input id="skill-description" v-model:value="form.description" placeholder="简短描述这个技能的用途" size="large" allow-clear :disabled="readonly" />
            </div>
            <div class="form-field">
              <label class="form-label" for="skill-tags"><TagsOutlined /> 标签</label>
              <a-select id="skill-tags" v-model:value="form.tags" mode="tags" placeholder="输入标签后按回车添加" size="large" :token-separators="[',', '，']" :disabled="readonly" />
            </div>
            <div class="form-field form-field--full">
              <label class="form-label" for="skill-content"><FileTextOutlined /> 技能内容<span class="form-hint">（支持 Markdown）</span></label>
              <a-textarea id="skill-content" v-model:value="form.content" placeholder="在这里编写技能的 Markdown 内容或提示词" class="skills-content-editor" :readonly="readonly" />
            </div>
          </div>
        </a-spin>
      </div>
    </div>
  </main>
</template>

<style scoped>
/* ── editor panel ── */
.skills-editor {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
  padding: 22px 24px 24px;
  background:
    radial-gradient(circle at 80% 10%, rgba(139, 92, 246, 0.07), transparent 30%),
    radial-gradient(circle at 10% 90%, rgba(53, 120, 255, 0.06), transparent 28%);
}




/* ── editor head ── */
.skills-editor-head {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 16px;
  padding: 16px;
  background:
    linear-gradient(135deg, rgba(255, 255, 255, 0.80), rgba(246, 250, 255, 0.58)),
    rgba(255, 255, 255, 0.42);
  border: 1px solid rgba(255, 255, 255, 0.82);
  border-radius: 16px;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.88),
    0 14px 34px rgba(27, 39, 66, 0.08);
  backdrop-filter: blur(18px) saturate(1.16);
  -webkit-backdrop-filter: blur(18px) saturate(1.16);
}

.skills-editor-title {
  display: flex;
  align-items: center;
  gap: 13px;
  min-width: 0;
}

.skills-title-icon {
  display: grid;
  flex: 0 0 auto;
  place-items: center;
  width: 44px;
  height: 44px;
  color: #fff;
  background: linear-gradient(135deg, var(--accent), var(--accent-2) 58%, var(--accent-5));
  border-radius: 13px;
  box-shadow: 0 14px 30px rgba(53, 120, 255, 0.22);
  font-size: 18px;
}

.skills-title-copy {
  min-width: 0;
}

.skills-editor-kicker {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 2px;
  color: var(--accent);
  font-size: 11px;
  font-weight: 850;
}

.status-dot {
  width: 7px;
  height: 7px;
  background: linear-gradient(135deg, var(--accent-3), var(--accent-2));
  border-radius: 999px;
  box-shadow: 0 0 0 3px rgba(88, 214, 141, 0.16);
}

.skills-editor-title h2 {
  margin: 0;
  font-size: 22px;
  font-weight: 800;
  color: var(--text);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.skills-editor-title p {
  max-width: 620px;
  margin: 3px 0 0;
  color: var(--muted);
  font-size: 13px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.skill-id-badge {
  display: inline-flex;
  align-items: center;
  padding: 4px 9px;
  background: rgba(53, 120, 255, 0.08);
  border: 1px solid rgba(53, 120, 255, 0.14);
  border-radius: 999px;
  font-size: 11.5px;
  color: #175199;
  white-space: nowrap;
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
}

.skill-id-badge code {
  font-family: 'JetBrains Mono', 'Fira Code', 'Cascadia Code', monospace;
  font-size: 11px;
}

/* ── form ── */
.skills-form {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  padding-bottom: 4px;
  scrollbar-width: none;
}

.skills-form::-webkit-scrollbar {
  display: none;
}

.skills-form-panel {
  min-height: 100%;
  padding: 18px;
  background:
    linear-gradient(135deg, rgba(255, 255, 255, 0.82), rgba(250, 252, 255, 0.66)),
    rgba(255, 255, 255, 0.48);
  border: 1px solid rgba(255, 255, 255, 0.82);
  border-radius: 18px;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.88),
    0 18px 46px rgba(27, 39, 66, 0.09);
  backdrop-filter: blur(20px) saturate(1.12);
  -webkit-backdrop-filter: blur(20px) saturate(1.12);
}

.form-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 18px;
  padding-bottom: 14px;
  border-bottom: 1px solid rgba(95, 111, 139, 0.12);
}

.form-panel-title {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  color: var(--accent);
}

.form-panel-title strong {
  display: block;
  color: var(--text);
  font-size: 15px;
  font-weight: 800;
}

.form-panel-title div {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.form-panel-chip {
  flex: 0 0 auto;
  padding: 5px 10px;
  color: #087681;
  background: rgba(234, 255, 244, 0.78);
  border: 1px solid rgba(88, 214, 141, 0.20);
  border-radius: 999px;
  font-size: 12px;
  font-weight: 780;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px 16px;
}

.form-field {
  display: grid;
  gap: 6px;
}

.form-field--full {
  grid-column: 1 / -1;
}

.form-label {
  font-size: 12px;
  font-weight: 800;
  color: var(--muted);
  letter-spacing: 0;
}

.form-required {
  color: #e02424;
  margin-left: 2px;
}

.form-hint {
  font-size: 11px;
  font-weight: 500;
  text-transform: none;
  color: var(--muted);
  opacity: 0.78;
  letter-spacing: 0;
  margin-left: 4px;
}

/* monospace content editor */
.skills-content-editor {
  font-family: 'JetBrains Mono', 'Fira Code', 'Cascadia Code', 'SF Mono', Menlo, monospace !important;
  font-size: 13px !important;
  line-height: 1.7 !important;
  min-height: 360px;
  resize: vertical;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.84), rgba(246, 250, 255, 0.66)),
    rgba(14, 20, 38, 0.025);
  border-color: rgba(53, 120, 255, 0.16);
  border-radius: 12px;
}

.skills-content-editor:hover {
  border-color: rgba(53, 120, 255, 0.38);
}

.skills-content-editor:focus {
  border-color: rgba(53, 120, 255, 0.56);
  box-shadow: 0 0 0 3px rgba(53, 120, 255, 0.10);
}

@media (max-width: 760px) {
  .skills-editor {
    min-height: 500px;
    padding: 18px;
  }

  .skills-editor-head {
    align-items: flex-start;
    flex-direction: column;
  }

  .skills-editor-title p {
    white-space: normal;
  }

  .form-grid {
    grid-template-columns: 1fr;
  }
}
</style>
