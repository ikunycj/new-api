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
import { test } from 'node:test'

import { api } from '@/lib/api'

import { runGroupIQTest, runGroupStatusTest } from '../api'
import { groupTestModelKey, resolveGroupTestModel } from './group-test-model'

test('a remembered model only applies to its account and group while it is available', () => {
  const group = {
    id: 42,
    test_model: 'default-chat',
    test_models: ['fast-chat'],
  }
  const saved = new Map([[groupTestModelKey(7, group.id), 'fast-chat']])
  const modelFor = (userId: number, monitor: typeof group) =>
    resolveGroupTestModel(
      monitor,
      saved.get(groupTestModelKey(userId, monitor.id)) ?? null
    )

  assert.equal(modelFor(7, group), 'fast-chat')
  assert.equal(modelFor(8, group), 'default-chat')
  assert.equal(modelFor(7, { ...group, id: 43 }), 'default-chat')
  assert.equal(
    modelFor(7, { ...group, test_model: 'new-default', test_models: [] }),
    'new-default'
  )
})

test('group tests send the selected model with the engine and leave the default to the server', async () => {
  const requests: [string, unknown][] = []
  const originalPost = api.post
  api.post = (async (url, body) => {
    const serialized = JSON.stringify(body)
    requests.push([url, JSON.parse(serialized)])
    return { data: { success: true, data: { result: {} } } }
  }) as typeof api.post
  try {
    await runGroupStatusTest(42, 'fast-chat')
    await runGroupIQTest(42, 'fingerprint', 'smart-chat')
    await runGroupIQTest(42, 'pelican', 'creative-chat')
    await runGroupStatusTest(42)
    await runGroupIQTest(42, 'pelican')
    assert.deepEqual(requests, [
      ['/api/group-status/42/test', { test_model: 'fast-chat' }],
      [
        '/api/group-status/42/iq-test',
        { engine: 'fingerprint', test_model: 'smart-chat' },
      ],
      [
        '/api/group-status/42/iq-test',
        { engine: 'pelican', test_model: 'creative-chat' },
      ],
      ['/api/group-status/42/test', {}],
      ['/api/group-status/42/iq-test', { engine: 'pelican' }],
    ])
  } finally {
    api.post = originalPost
  }
})
