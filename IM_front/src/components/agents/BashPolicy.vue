<script setup>
// policy: { danger_policy, auto_confirm }。只对这个智能体的 bash 生效。
const policy = defineModel('policy', { type: Object, required: true })
function change(changes) { policy.value = { ...policy.value, ...changes } }
</script>

<template>
  <div class="bash-policy">
    <span>遇到高危命令（rm、sudo、kill、git push 等）时</span>
    <a-segmented :value="policy.danger_policy" :options="[{ label: '直接拒绝', value: 'reject' }, { label: '需要确认', value: 'confirm' }]"
      aria-label="高危命令的处理方式" @change="danger_policy => change({ danger_policy })" />
    <template v-if="policy.danger_policy === 'confirm'">
      <span>确认方式</span>
      <a-segmented :value="policy.auto_confirm" aria-label="确认方式"
        :options="[{ label: '先问我', value: 'ask' }, { label: '自动批准', value: 'approve' }, { label: '自动拒绝', value: 'reject' }]"
        @change="auto_confirm => change({ auto_confirm })" />
      <span v-if="policy.auto_confirm === 'ask'">在会话里选择“本会话都允许”以后，同类命令不再询问。</span>
    </template>
    <span v-else>会话打开“完全访问”时仍会直接执行。</span>
    <template v-if="policy.danger_policy === 'confirm'">
      <a-alert v-if="policy.auto_confirm === 'approve'" type="warning" show-icon message="高危命令会直接执行，不再询问" />
    </template>
  </div>
</template>

<style scoped>
.bash-policy { display: grid; justify-items: start; gap: 6px; }
.bash-policy > span { color: var(--muted); font-size: 12px; }
</style>
