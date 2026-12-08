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
import { describe, test } from 'node:test'

import { ROLE } from '@/lib/roles'

import { transformFormDataToPayload } from './user-form'

describe('user form payload', () => {
  test('preserves the selected user group when creating a user', () => {
    const payload = transformFormDataToPayload({
      username: 'business-user',
      display_name: 'Business User',
      password: 'password123',
      role: 1,
      group: 'premium',
    })

    assert.equal(payload.group, 'premium')
  })

  test('sends editable roles when saving a role change', () => {
    for (const role of [ROLE.USER, ROLE.AGENT, ROLE.ADMIN]) {
      const payload = transformFormDataToPayload(
        { username: 'alice', role },
        { userId: 2, roleChanged: true }
      )
      assert.equal(payload.role, role)
    }
  })

  test('omits role for profile-only updates and never submits super admin', () => {
    const profileUpdate = transformFormDataToPayload(
      { username: 'alice', role: ROLE.ADMIN },
      { userId: 2 }
    )
    const rootUpdate = transformFormDataToPayload(
      { username: 'root', role: ROLE.SUPER_ADMIN },
      { userId: 1, roleChanged: true }
    )
    assert.equal(Object.hasOwn(profileUpdate, 'role'), false)
    assert.equal(Object.hasOwn(rootUpdate, 'role'), false)
  })
})
