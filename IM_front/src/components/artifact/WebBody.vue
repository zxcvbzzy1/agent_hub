<script setup>
import { computed } from 'vue'
import { CloudServerOutlined, GlobalOutlined } from '@ant-design/icons-vue'
import { artifactTitle, frameSandbox, webUrl } from '@/utils/artifacts'

// 网页产物和部署预览。deployment 是部署的当前状态，网页产物没有。
const props = defineProps({ artifact: { type: Object, required: true }, deployment: { type: Object, default: null }, expanded: Boolean })
const url = computed(() => webUrl(props.deployment ? props.deployment.url : props.artifact.url))
const html = computed(() => props.deployment ? '' : props.artifact.html || '')
const label = computed(() => props.deployment ? props.artifact.command || url.value
  : props.artifact.preview_title || url.value || artifactTitle(props.artifact))
</script>

<template>
  <div class="artifact-body artifact-web-body">
    <p v-if="deployment?.status === 'failed'" class="artifact-deploy-error">{{ deployment.error || '部署失败，请检查日志。' }}</p>
    <p v-else-if="deployment && deployment.status !== 'running'" class="artifact-deploy-info">服务已关闭。</p>
    <template v-else>
      <div class="artifact-web-bar">
        <CloudServerOutlined v-if="deployment" /><GlobalOutlined v-else />
        <span class="artifact-web-title">{{ label }}</span>
      </div>
      <a v-if="!expanded && url" :href="url" target="_blank" rel="noopener" class="artifact-web-link">{{ url }}</a>
      <iframe v-else-if="expanded && html" class="artifact-web-frame" :srcdoc="html" :title="label" :sandbox="frameSandbox('')" referrerpolicy="no-referrer"></iframe>
      <iframe v-else-if="expanded && url" class="artifact-web-frame" :src="url" :title="label" :sandbox="frameSandbox(url)" referrerpolicy="no-referrer"></iframe>
      <a-empty v-else-if="!html && !url" description="缺少网页内容" :image-style="{ height: '40px' }" />
    </template>
  </div>
</template>

<style scoped>
.artifact-web-body {
  padding: 0;
}
.artifact-web-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  font-size: 12px;
  color: var(--muted);
  border-bottom: 1px solid var(--line);
}
.artifact-web-title {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.artifact-web-frame {
  width: 100%;
  height: 65vh;
  border: 0;
  display: block;
  background: var(--panel);
}
.artifact-web-link {
  display: block;
  padding: 12px;
  word-break: break-all;
}
.artifact-deploy-info {
  padding: 12px;
  margin: 0;
  color: var(--muted);
  font-size: 13px;
}
.artifact-deploy-error {
  padding: 12px;
  margin: 0;
  color: var(--danger);
  font-size: 13px;
  white-space: pre-wrap;
  word-break: break-word;
}
</style>
