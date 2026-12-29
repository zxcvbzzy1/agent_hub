<script setup>
import { BookOutlined, PlusOutlined } from '@ant-design/icons-vue'

defineProps({ skills: { type: Array, required: true }, activeId: { type: String, default: '' }, creating: Boolean, loading: Boolean })
defineEmits(['select', 'create'])

const palette = ['blue', 'cyan', 'green', 'purple', 'orange', 'geekblue', 'magenta']
const tagColor = tag => palette[[...tag].reduce((sum, char) => (sum * 31 + char.charCodeAt(0)) & 0xffffff, 0) % palette.length]
</script>

<template>
  <aside class="skills-sidebar">
    <div class="skills-sidebar-head">
      <div><span class="skills-sidebar-kicker">SKILLS</span><h2>技能库</h2></div>
      <span class="skills-count">{{ skills.length }} 个技能</span>
      <a-button type="primary" class="skills-new-button" @click="$emit('create')"><template #icon><PlusOutlined /></template>新建</a-button>
    </div>
    <div class="skills-list-scroll">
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
          <a-tag v-for="tag in (skill.tags || []).slice(0, 4)" :key="tag" :color="tagColor(tag)" class="skill-tag">{{ tag }}</a-tag>
        </div>
      </div>
    </div>
  </aside>
</template>

<style scoped>
/* ── sidebar ── */
.skills-sidebar {
  display: flex;
  flex-direction: column;
  min-height: 0;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.70), rgba(255, 255, 255, 0.48)),
    radial-gradient(circle at 20% 4%, rgba(139, 92, 246, 0.12), transparent 28%);
  border-right: 1px solid rgba(255, 255, 255, 0.62);
  backdrop-filter: blur(20px);
}

.skills-sidebar-head {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  flex: 0 0 auto;
  gap: 12px;
  padding: 18px 16px 14px;
  background:
    linear-gradient(135deg, rgba(255, 255, 255, 0.76), rgba(245, 250, 255, 0.48)),
    rgba(255, 255, 255, 0.35);
  border-bottom: 1px solid rgba(255, 255, 255, 0.62);
}

.skills-sidebar-kicker {
  display: block;
  margin-bottom: 2px;
  color: var(--accent);
  font-size: 10px;
  font-weight: 850;
  letter-spacing: 0.08em;
}

.skills-sidebar-head h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 800;
  color: var(--text);
}

.skills-count {
  justify-self: end;
  padding: 4px 9px;
  color: #175199;
  background: rgba(255, 255, 255, 0.66);
  border: 1px solid rgba(255, 255, 255, 0.82);
  border-radius: 999px;
  box-shadow: 0 8px 20px rgba(27, 39, 66, 0.05);
  font-size: 12px;
  font-weight: 750;
}

.skills-new-button {
  grid-column: 1 / -1;
  height: 36px;
  border-radius: 10px;
}

.skills-sidebar-head .ant-btn-primary,
.skills-save-button {
  background: linear-gradient(135deg, var(--accent), var(--accent-2));
  border: 0;
  box-shadow: 0 8px 18px rgba(53, 120, 255, 0.20);
}

.skills-list-scroll {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  padding: 12px;
  display: grid;
  align-content: start;
  gap: 8px;
  scrollbar-width: none;
}

.skills-list-scroll::-webkit-scrollbar {
  display: none;
}

/* ── skill card ── */
.skill-card {
  position: relative;
  padding: 13px;
  background: rgba(255, 255, 255, 0.58);
  border: 1px solid rgba(255, 255, 255, 0.56);
  border-radius: 12px;
  box-shadow: 0 6px 16px rgba(27, 39, 66, 0.04);
  cursor: pointer;
  transition:
    transform 0.18s ease,
    box-shadow 0.18s ease,
    background 0.18s ease;
  display: grid;
  gap: 4px;
}

.skill-card:hover {
  transform: translateY(-1px);
  background: rgba(255, 255, 255, 0.82);
  box-shadow: 0 12px 28px rgba(27, 39, 66, 0.08);
}

.skill-card--active {
  background:
    linear-gradient(135deg, rgba(53, 120, 255, 0.16), rgba(24, 198, 212, 0.12)),
    rgba(255, 255, 255, 0.88);
  border-color: rgba(53, 120, 255, 0.24);
  box-shadow: 0 12px 28px rgba(53, 120, 255, 0.10);
}

.skill-card--active::before {
  position: absolute;
  top: 12px;
  bottom: 12px;
  left: 0;
  width: 3px;
  content: "";
  background: linear-gradient(180deg, var(--accent), var(--accent-2));
  border-radius: 999px;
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
  background: linear-gradient(135deg, var(--accent), var(--accent-2));
  border-radius: 10px;
  box-shadow: 0 10px 22px rgba(53, 120, 255, 0.20);
}

.skill-card-name {
  display: block;
  color: var(--text);
  font-weight: 760;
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
  border-radius: 999px;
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
  color: rgba(139, 92, 246, 0.36);
}

.skills-empty p {
  margin: 0;
  font-size: 13px;
}

.muted {
  color: var(--muted);
}

@media (max-width: 760px) {
  .skills-sidebar {
    height: min(400px, 50vh);
    border-right: 0;
    border-bottom: 1px solid rgba(255, 255, 255, 0.62);
  }
}
</style>
