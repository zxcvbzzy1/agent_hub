<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { useKnowledgeStore } from '@/stores/knowledge'

// 新建或修改知识库。没有传 base 时是新建。
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ base: { type: Object, default: null } })
const emit = defineEmits(['saved'])
const knowledge = useKnowledgeStore()
const form = reactive({ name: '', description: '' })
const busy = ref(false)
const valid = computed(() => Boolean(form.name.trim()))
watch(open, value => { if (value) Object.assign(form, { name: props.base?.name || '', description: props.base?.description || '' }) })

async function save() {
  if (!valid.value || busy.value) return
  busy.value = true
  const payload = { name: form.name.trim(), description: form.description.trim() }
  try {
    const item = props.base ? await knowledge.update(props.base.base_id, payload) : await knowledge.create(payload)
    open.value = false
    emit('saved', item)
  } catch { /* 请求层已经提示错误。 */ } finally { busy.value = false }
}
</script>

<template>
  <a-modal v-model:open="open" :title="base ? '修改知识库' : '新建知识库'" ok-text="保存" cancel-text="取消" :confirm-loading="busy"
    :ok-button-props="{ disabled: !valid }" @ok="save">
    <a-form layout="vertical">
      <a-form-item label="名称" html-for="knowledge-name" required>
        <a-input id="knowledge-name" v-model:value="form.name" :maxlength="60" placeholder="例如：公司制度" @press-enter="save" />
      </a-form-item>
      <a-form-item label="说明" html-for="knowledge-description" extra="智能体根据名称和说明判断要不要查这个知识库，写清楚里面有什么。">
        <a-textarea id="knowledge-description" v-model:value="form.description" :maxlength="500" :rows="3" placeholder="例如：差旅、报销、请假和采购的规定" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
