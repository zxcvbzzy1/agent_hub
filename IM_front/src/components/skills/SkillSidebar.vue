<script setup>
import { BookOutlined, PlusOutlined } from '@ant-design/icons-vue'
import SubSidebar from '@/components/layout/SubSidebar.vue'

defineProps({ skills: { type: Array, required: true }, activeId: { type: String, default: '' }, creating: Boolean, loading: Boolean })
defineEmits(['select', 'create'])
</script>

<template>
  <SubSidebar title="技能" :note="`${skills.length} 个技能`">
    <template #actions>
      <a-tooltip title="新建技能">
        <a-button shape="circle" aria-label="新建技能" @click="$emit('create')"><template #icon><PlusOutlined /></template></a-button>
      </a-tooltip>
    </template>
    <div class="skills-list">
      <template v-if="loading && !skills.length">
        <div v-for="n in 4" :key="n" class="skill-card skill-card--skeleton"><a-skeleton active :paragraph="{ rows: 1 }" /></div>
      </template>
      <div v-else-if="!skills.length && !creating" class="skills-empty">
        <BookOutlined class="skills-empty-icon" />
        <p>还没有技能</p>
        <a-button type="primary" @click="$emit('create')">创建第一个技能</a-button>
      </div>
      <div v-if="creating" class="skill-card skill-card--active skill-card--new">
        <div class="skill-card-new-icon"><PlusOutlined /></div>
        <div><strong class="skill-card-name">新建技能</strong><span class="skill-card-desc muted">未保存草稿</span></div>
      </div>
      <div v-for="skill in skills" :key="skill.id" class="skill-card" :class="{ 'skill-card--active': activeId === skill.id && !creating }"
        role="button" tabindex="0" @click="$emit('select', skill)" @keydown.enter="$emit('select', skill)">
        <strong class="skill-card-name">{{ skill.name }}</strong>
        <span v-if="skill.description" class="skill-card-desc muted">{{ skill.description }}</span>
        <div v-if="skill.builtin || skill.tags?.length" class="skill-card-tags">
          <a-tag v-if="skill.builtin" class="skill-tag">内置</a-tag>
          <a-tag v-for="tag in (skill.tags || []).slice(0, 4)" :key="tag" class="skill-tag">{{ tag }}</a-tag>
        </div>
      </div>
    </div>
  </SubSidebar>
</template>

<style scoped>
.skills-list {
  display: grid;
  gap: 2px;
}

/* ── skill card ── */
.skill-card {
  position: relative;
  display: grid;
  gap: 4px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: background 0.16s ease;
}

.skill-card:hover {
  background: var(--hover);
}

.skill-card--active,
.skill-card--active:hover {
  background: var(--accent-soft);
}


.skill-card--new {
  grid-template-columns: 34px minmax(0, 1fr);
  align-items: center;
  gap: 10px;
}

.skill-card-new-icon {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  color: #fff;
  background: var(--accent);
  border-radius: var(--radius-sm);
}

.skill-card-name {
  display: block;
  color: var(--text);
  font-weight: 600;
  font-size: 13.5px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.skill-card-desc {
  display: block;
  font-size: 12px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.skill-card-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 3px;
  margin-top: 4px;
}

.skill-tag {
  font-size: 11px;
  border-radius: 4px;
  margin: 0;
  padding: 0 7px;
  line-height: 18px;
}

/* ── skeleton ── */
.skill-card--skeleton {
  cursor: default;
  pointer-events: none;
  min-height: 64px;
}

/* ── empty state ── */
.skills-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 40px 16px;
  text-align: center;
  color: var(--muted);
}

.skills-empty-icon {
  font-size: 36px;
  color: var(--line-strong);
}

.skills-empty p {
  margin: 0;
  font-size: 13px;
}

.muted {
  color: var(--muted);
}
</style>
