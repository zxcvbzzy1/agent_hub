import { test } from 'node:test'
import assert from 'node:assert/strict'
import { emptySources, moveSource, sameLayout, uncachedSources } from './contextLayout.js'

const source = (provider_id, stable = false, enabled = true) => ({ provider_id, stable, enabled })
const names = items => items.map(item => item.provider_id).join('')

test('moving a source keeps the others in order', () => {
  const items = ['a', 'b', 'c'].map(name => source(name))
  assert.equal(names(moveSource(items, 0, 2)), 'bca')
  assert.equal(names(moveSource(items, 2, 0)), 'cab')
  assert.equal(moveSource(items, 0, -1), items)
  assert.equal(moveSource(items, 2, 3), items)
  assert.equal(names(items), 'abc')
})

test('only stable sources behind a changing one lose the cache', () => {
  assert.deepEqual(uncachedSources([source('pinned', true), source('memory', true), source('history')]), [])
  assert.deepEqual(uncachedSources([source('pinned', true), source('history'), source('memory', true)]), ['memory'])
  assert.deepEqual(uncachedSources([source('history', false, false), source('memory', true)]), [])
  assert.deepEqual(uncachedSources([source('history'), source('memory', true, false)]), [])
})

test('layouts differ by order or switch only', () => {
  const items = [source('a'), source('b')]
  assert.ok(sameLayout(items, [{ provider_id: 'a', enabled: true }, { provider_id: 'b', enabled: true }]))
  assert.ok(!sameLayout(items, [...items].reverse()))
  assert.ok(!sameLayout(items, [source('a'), source('b', false, false)]))
})

test('disabled sources are not reported as empty', () => {
  const layout = [source('history'), source('skill'), source('memory', true, false)]
  assert.deepEqual(emptySources(layout, [{ provider_id: 'history' }]), ['skill'])
})
