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

import { useAuthStore } from './auth-store'
import { useOnboardingStore } from './onboarding-store'

const { setUser, reset } = useAuthStore.getState().auth
const user = { id: 1, username: 'first', role: 1 }
const { start, advance, finish } = useOnboardingStore.getState()

afterEach(() => {
  reset()
  finish()
})

test('a profile refresh preserves the import step and the previous overview step', () => {
  setUser({ ...user, onboarding_required: true })
  start()
  advance({ overview: 'pricing' })
  setUser({ ...user, onboarding_required: false })
  assert.equal(useOnboardingStore.getState().progress?.overview, 'pricing')
  advance({ keys: 'import' })
  setUser({ ...user, request_count: 1 })
  assert.deepEqual(useOnboardingStore.getState().progress, {
    overview: 'pricing',
    keys: 'import',
  })
})

test('a pending navigation cannot restart a skipped tour', () => {
  start()
  assert.equal(useOnboardingStore.getState().progress?.keys, 'create')
  finish()
  advance({ keys: 'import' })
  assert.equal(useOnboardingStore.getState().progress, null)
})

test('a different account never inherits an ongoing key guide', () => {
  setUser(user)
  start()
  advance({ keys: 'import' })
  setUser({ ...user, id: 2 })
  assert.equal(useOnboardingStore.getState().progress, null)
})
