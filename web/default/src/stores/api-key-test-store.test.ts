/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import { useApiKeyTestStore } from './api-key-test-store'
import { useAuthStore } from './auth-store'

const originalFetch = globalThis.fetch
function delayedResponse() {
  let resolve!: (response: Response) => void
  const promise = new Promise<Response>((fulfill) => {
    resolve = fulfill
  })
  return { resolve, promise }
}

const args = [
  'https://example.test/v1',
  1,
  'sk-fixture',
  'model',
  'openai',
  { mode: 'availability' },
] as const

afterEach(() => {
  globalThis.fetch = originalFetch
  useAuthStore.getState().auth.reset()
  useApiKeyTestStore.setState({ records: [] })
})

test('cancelled retry cannot overwrite the previous result or a later run', async () => {
  const { start, cancel } = useApiKeyTestStore.getState()
  const reply = (content: string) =>
    Response.json({ choices: [{ message: { content } }] })
  globalThis.fetch = async () => reply('first')
  await start(...args)
  const previous = useApiKeyTestStore.getState().records[0].completed
  assert.ok(previous?.result.success)
  assert.equal(previous.result.preview, 'first')

  const delayed = delayedResponse()
  let calls = 0
  let signal: AbortSignal | null | undefined
  globalThis.fetch = async (_url, init) => {
    calls += 1
    signal = init?.signal
    return delayed.promise
  }
  const retry = start(...args)
  await start(...args)
  assert.equal(calls, 1)
  cancel(useApiKeyTestStore.getState().records[0])
  assert.ok(signal?.aborted)
  assert.equal(useApiKeyTestStore.getState().records[0].completed, previous)

  globalThis.fetch = async () =>
    Response.json({ error: { message: 'Fixture error' } }, { status: 403 })
  await start(...args)
  delayed.resolve(reply('cancelled response'))
  await retry
  const latest = useApiKeyTestStore.getState().records[0].completed?.result
  assert.ok(latest && !latest.success)
  assert.equal(latest.message, 'Fixture error')
})

test('changing accounts removes results and ignores pending replies from the previous account', async () => {
  const { start } = useApiKeyTestStore.getState()
  const { setUser } = useAuthStore.getState().auth
  setUser({ id: 1, username: 'first', role: 1 })
  globalThis.fetch = async () =>
    Response.json({ error: 'denied' }, { status: 403 })
  await start(...args)
  const delayed = delayedResponse()
  globalThis.fetch = async () => delayed.promise
  const pending = start(...args)
  setUser({ id: 2, username: 'second', role: 1 })
  assert.equal(useApiKeyTestStore.getState().records.length, 0)
  delayed.resolve(
    Response.json({ choices: [{ message: { content: 'previous account' } }] })
  )
  await pending
  assert.equal(useApiKeyTestStore.getState().records.length, 0)
})
