import { onUnmounted, ref, watch } from 'vue'

/** 元素的实时高度。target 是模板引用，可以指向组件或元素，元素换了以后重新测量。 */
export function useElementHeight(target) {
  const height = ref(0)
  const observer = new ResizeObserver(([entry]) => { height.value = entry.target.getBoundingClientRect().height })
  watch(target, value => {
    observer.disconnect()
    if (value) observer.observe(value.$el || value)
  }, { immediate: true, flush: 'post' })
  onUnmounted(() => observer.disconnect())
  return height
}
