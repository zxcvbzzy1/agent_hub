import test from 'node:test'
import assert from 'node:assert/strict'
import { createUUID } from './uuid.js'

function replaceGlobal(t, name, value) {
  const descriptor = Object.getOwnPropertyDescriptor(globalThis, name)
  Object.defineProperty(globalThis, name, { configurable: true, value })
  t.after(() => {
    if (descriptor) Object.defineProperty(globalThis, name, descriptor)
    else delete globalThis[name]
  })
}

test('uses native randomUUID with its Crypto receiver when available', t => {
  const crypto = {
    randomUUID() {
      assert.equal(this, crypto)
      return 'c974e3ac-57b6-4086-84c4-d0bbc07fc107'
    },
    getRandomValues() { assert.fail('native UUID should be used') },
  }
  replaceGlobal(t, 'crypto', crypto)
  assert.equal(createUUID(), 'c974e3ac-57b6-4086-84c4-d0bbc07fc107')
})

test('generates UUID v4 with secure random bytes when randomUUID is unavailable', t => {
  const crypto = {
    getRandomValues(bytes) {
      assert.equal(this, crypto)
      assert.ok(bytes instanceof Uint8Array)
      assert.equal(bytes.length, 16)
      return bytes.fill(0xff)
    },
  }
  replaceGlobal(t, 'crypto', crypto)
  assert.equal(createUUID(), 'ffffffff-ffff-4fff-bfff-ffffffffffff')
})
