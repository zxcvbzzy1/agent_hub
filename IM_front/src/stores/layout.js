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
    /** 点一级目录：换到别的页面时展开二级，再点当前页面时收起或展开。窄屏的抽屉里二级一直显示。 */
    selectMain(current) {
      if (!this.drawerOpen) this.setSubOpen(!current || !this.subOpen)
    },
    setDrawer(open) { this.drawerOpen = open },
  },
})
