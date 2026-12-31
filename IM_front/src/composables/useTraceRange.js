import { computed, onUnmounted, reactive } from 'vue'
import { clamp } from '@/utils/traceScale'

const SMALLEST = 0.004 // 选区的最小宽度，占整条时间线的比例
const DRAG_PIXELS = 4
const KEY_STEP = 0.01

/** 时间线上的选区。span 是时间线的起止时间，from、to 为 null 时跟随它。 */
export function useTraceRange(scale, span, pick) {
  const saved = reactive({ from: null, to: null })
  const from = computed(() => clamp(saved.from ?? span.value.start, span.value.start, span.value.end))
  const to = computed(() => clamp(saved.to ?? span.value.end, from.value, span.value.end))
  const left = computed(() => scale.value.position(from.value))
  const right = computed(() => scale.value.position(to.value))
  const full = computed(() => saved.from == null && saved.to == null)
  let stop = null

  function set(start, finish) {
    saved.from = start <= 0.0005 ? null : scale.value.time(start)
    saved.to = finish >= 0.9995 ? null : scale.value.time(finish)
  }
  function reset() { saved.from = saved.to = null }
  /** 选中一项所在的时间。瞬时事件两侧各留一点，方便看到它。 */
  function select(item) {
    const place = scale.value.position(item.start)
    const single = item.start === item.end
    saved.from = single ? scale.value.time(clamp(place - SMALLEST, 0, 1)) : item.start
    if (item.live) saved.to = null
    else saved.to = single ? scale.value.time(clamp(place + SMALLEST, 0, 1)) : item.end
  }

  const moves = {
    left: (place, start) => [Math.min(place, start.right - SMALLEST), start.right],
    right: (place, start) => [start.left, Math.max(place, start.left + SMALLEST)],
    move(place, start) {
      const size = start.right - start.left
      const begin = clamp(start.left + place - start.place, 0, 1 - size)
      return [begin, begin + size]
    },
    draw: (place, start) => [Math.min(place, start.place), Math.max(place, start.place)],
  }

  function press(event, plot) {
    if (event.button) return
    stop?.()
    const box = plot.getBoundingClientRect()
    const place = value => clamp((value.clientX - box.left) / box.width, 0, 1)
    const grip = event.target.closest('[data-grip]')?.dataset.grip || 'draw'
    const itemId = event.target.closest('[data-item]')?.dataset.item
    const start = { place: place(event), left: left.value, right: right.value }
    let moved = false
    const move = value => {
      if (!moved && Math.abs(value.clientX - event.clientX) < DRAG_PIXELS) return
      moved = true
      set(...moves[grip](place(value), start))
    }
    const finish = value => {
      stop()
      if (value.type === 'pointerup' && !moved && itemId) pick(itemId)
    }
    stop = () => {
      window.removeEventListener('pointermove', move)
      for (const name of ['pointerup', 'pointercancel']) window.removeEventListener(name, finish)
      stop = null
    }
    window.addEventListener('pointermove', move)
    for (const name of ['pointerup', 'pointercancel']) window.addEventListener(name, finish)
  }

  function nudge(grip, event) {
    const step = { ArrowLeft: -KEY_STEP, ArrowRight: KEY_STEP }[event.key]
    if (!step) return
    event.preventDefault()
    const start = { left: left.value, right: right.value }
    set(...moves[grip](clamp(start[grip] + step, 0, 1), start))
  }

  onUnmounted(() => stop?.())
  return { from, to, left, right, full, reset, select, press, nudge }
}
