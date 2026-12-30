import { defineStore } from 'pinia'

const read = key => localStorage.getItem(`im:layout:${key}`) !== 'false'
function write(key, value) {
  try { localStorage.setItem(`im:layout:${key}`, value) } catch { /* 存储不可用时只在本页有效。 */ }
}

/** 两级边栏的展开状态。窄屏时两级一起放在抽屉里，不受展开状态影响。 */
export const useLayoutStore = defineStore('layout', {
  state: () => ({ mainOpen: read('main-open'), subOpen: read('sub-open'), drawerOpen: false }),
  actions: {
    toggleMain() {
      this.mainOpen = !this.mainOpen
      write('main-open', this.mainOpen)
    },
    setSubOpen(open) {
      this.subOpen = open
      write('sub-open', open)
    },
    setDrawer(open) { this.drawerOpen = open },
  },
})
