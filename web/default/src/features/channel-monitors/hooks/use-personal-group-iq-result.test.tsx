/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import assert from 'node:assert/strict'
import { afterEach, beforeEach, test } from 'node:test'

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderToStaticMarkup } from 'react-dom/server'

import type { GroupIQTestResult } from '../types'
import {
  savePersonalGroupIQResult,
  usePersonalGroupIQResult,
} from './use-personal-group-iq-result'

const original = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
const entries = new Map<string, string>()
const animation: GroupIQTestResult = {
  id: 0,
  model: 'creative-chat',
  engine: 'pelican',
  status: 'success',
  completed_at: 1_790_000_000,
  duration_ms: 1250,
  html: '<svg><circle r="10"/></svg>',
}

beforeEach(() => {
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: (key: string) => entries.get(key) ?? null,
      setItem: (key: string, value: string) => entries.set(key, value),
      removeItem: (key: string) => entries.delete(key),
    },
  })
})

afterEach(() => {
  entries.clear()
  if (original) Object.defineProperty(globalThis, 'localStorage', original)
  else Reflect.deleteProperty(globalThis, 'localStorage')
})

function read(
  client: QueryClient,
  userId: number,
  monitorId: number,
  now = animation.completed_at
) {
  let result: GroupIQTestResult | null | undefined
  function Viewer() {
    result = usePersonalGroupIQResult(userId, monitorId, now)
    return null
  }
  renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <Viewer />
    </QueryClientProvider>
  )
  return result
}

test('the full animation survives a reload for its account and monitor until exactly 30 days', () => {
  const client = new QueryClient()
  assert.equal(read(client, 7, 42), null)
  savePersonalGroupIQResult(client, 7, 42, animation)
  assert.deepEqual(read(client, 7, 42), animation)
  const expires = animation.completed_at + 30 * 86400
  const reloaded = new QueryClient()
  assert.equal(read(reloaded, 8, 42), null)
  assert.equal(read(reloaded, 7, 43), null)
  assert.deepEqual(read(reloaded, 7, 42, expires - 1), animation)
  assert.equal(read(reloaded, 7, 42, expires), null)
  assert.equal(read(new QueryClient(), 7, 42, expires), null)
  assert.equal(entries.size, 0)
})

test('a new unscored or failed result replaces the previous result without losing its details', () => {
  const client = new QueryClient()
  savePersonalGroupIQResult(client, 7, 42, animation)
  const partial: GroupIQTestResult = {
    id: 0,
    model: 'chat',
    engine: 'fingerprint',
    status: 'inconclusive',
    completed_at: animation.completed_at + 1,
    analysis: { decision: 'partial', probability: null },
  }
  savePersonalGroupIQResult(client, 7, 42, partial)
  assert.deepEqual(
    read(new QueryClient(), 7, 42, partial.completed_at),
    partial
  )
  const failed: GroupIQTestResult = {
    ...partial,
    status: 'error',
    error_message: 'Test failed',
  }
  savePersonalGroupIQResult(client, 7, 42, failed)
  assert.deepEqual(read(new QueryClient(), 7, 42, failed.completed_at), failed)
})

test('invalid stored results do not mask the default IQ test', () => {
  savePersonalGroupIQResult(new QueryClient(), 7, 42, animation)
  const [key] = entries.keys()
  for (const raw of [
    '{',
    JSON.stringify({ ...animation, html: {} }),
    JSON.stringify({ ...animation, analysis: { decision: [] } }),
  ]) {
    entries.set(key, raw)
    assert.equal(read(new QueryClient(), 7, 42), null)
  }
})

test('an unavailable browser store reports failure while preserving the new result in the current tab', () => {
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    get() {
      throw new Error('Storage blocked')
    },
  })
  const client = new QueryClient()
  assert.equal(read(client, 7, 42), null)
  assert.throws(
    () => savePersonalGroupIQResult(client, 7, 42, animation),
    /Storage blocked/
  )
  assert.deepEqual(read(client, 7, 42), animation)
})
