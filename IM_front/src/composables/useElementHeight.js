import { onMounted, onUnmounted, ref } from 'vue'

/** 元素的实时高度。target 是模板引用，可以指向组件或元素。 */
export function useElementHeight(target) {
  const height = ref(0)
  const observer = new ResizeObserver(([entry]) => { height.value = entry.target.getBoundingClientRect().height })
  onMounted(() => { if (target.value) observer.observe(target.value.$el || target.value) })
  onUnmounted(() => observer.disconnect())
  return height
}
