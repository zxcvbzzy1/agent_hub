import assert from 'node:assert/strict'
import { beforeEach, test } from 'node:test'
import { createPinia, setActivePinia } from 'pinia'
import { useLayoutStore } from './layout.js'

const saved = new Map()
globalThis.localStorage = {
  getItem: key => saved.get(key) ?? null,
  setItem: (key, value) => saved.set(key, String(value)),
}
beforeEach(() => { saved.clear(); setActivePinia(createPinia()) })

test('再点当前的一级目录，二级收起后又展开，并记住状态', () => {
  const layout = useLayoutStore()
  layout.selectMain(true)
  assert.equal(layout.subOpen, false)
  assert.equal(saved.get('im:layout:sub-open'), 'false')
  layout.selectMain(true)
  assert.equal(layout.subOpen, true)
})

test('换到别的一级目录时总是展开二级', () => {
  const layout = useLayoutStore()
  layout.setSubOpen(false)
  layout.selectMain(false)
  assert.equal(layout.subOpen, true)
  layout.selectMain(false)
  assert.equal(layout.subOpen, true)
})

test('窄屏抽屉里点一级目录不改变大屏的展开状态', () => {
  const layout = useLayoutStore()
  layout.setDrawer(true)
  layout.selectMain(true)
  assert.equal(layout.subOpen, true)
  assert.equal(saved.size, 0)
})
