<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { message } from 'ant-design-vue'
import { FileTextOutlined } from '@ant-design/icons-vue'
import { copySkill, createSkill, deleteSkill, getSkill, listSkills, updateSkill } from '@/api/skills'
import SkillEditor from '@/components/skills/SkillEditor.vue'
import SkillSidebar from '@/components/skills/SkillSidebar.vue'
import SubSidebarToggle from '@/components/layout/SubSidebarToggle.vue'
import { useLayoutStore } from '@/stores/layout'

const emptyForm = () => ({ id: '', name: '', description: '', tags: [], content: '', builtin: false })
const layout = useLayoutStore()
const skills = ref([])
const form = reactive(emptyForm())
const creating = ref(false)
const listLoading = ref(false)
const loading = ref(false)
const busy = ref(false)
const selected = computed(() => creating.value || Boolean(form.id))
let request = 0

async function loadList() {
  listLoading.value = true
  try { skills.value = (await listSkills()).items } catch { /* 请求层已经提示错误。 */ } finally { listLoading.value = false }
}
function show(item) {
  creating.value = false
  Object.assign(form, emptyForm(), item, { tags: [...(item.tags || [])] })
}
async function select(skill) {
  const current = ++request
  layout.setDrawer(false)
  show(skill)
  loading.value = true
  try {
    const { item } = await getSkill(skill.id)
    if (current === request) show(item)
  } catch { /* 请求层已经提示错误，先显示列表里的内容。 */ } finally { if (current === request) loading.value = false }
}
function create() {
  request++
  layout.setDrawer(false)
  loading.value = false
  Object.assign(form, emptyForm())
  creating.value = true
}
async function run(work) {
  busy.value = true
  try {
    await work()
    await loadList()
  } catch { /* 请求层已经提示错误。 */ } finally { busy.value = false }
}
function save() {
  if (!form.name.trim()) { message.warning('技能名称不能为空'); return }
  run(async () => {
    const payload = { name: form.name.trim(), description: form.description.trim(), tags: form.tags, content: form.content }
    const { item } = await (creating.value ? createSkill(payload) : updateSkill(form.id, payload))
    message.success(creating.value ? '技能已创建' : '技能已保存')
    show(item)
  })
}
const copy = () => run(async () => {
  const { item } = await copySkill(form.id)
  message.success('已复制，可以修改这一份')
  show(item)
})
const remove = () => run(async () => {
  await deleteSkill(form.id)
  message.success('技能已删除')
  Object.assign(form, emptyForm())
})
onMounted(loadList)
</script>

<template>
  <div class="skills-workspace">
    <SkillSidebar :skills="skills" :active-id="form.id" :creating="creating" :loading="listLoading" @select="select" @create="create" />
    <SkillEditor v-if="selected" :form="form" :creating="creating" :loading="loading" :busy="busy" @save="save" @copy="copy" @remove="remove" />
    <div v-else class="skills-placeholder">
      <SubSidebarToggle class="placeholder-toggle" />
      <FileTextOutlined class="skills-placeholder-icon" />
      <p>从二级边栏选择一个技能查看或编辑，或者新建一个</p>
    </div>
  </div>
</template>

<style scoped>
.skills-workspace {
  position: relative;
  height: 100%;
  overflow: hidden;
}

.skills-placeholder {
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 14px;
  color: var(--muted);
  text-align: center;
}

.skills-placeholder-icon {
  font-size: 52px;
  color: var(--line-strong);
}

.skills-placeholder p {
  margin: 0;
  font-size: 14px;
  max-width: 280px;
}
</style>
