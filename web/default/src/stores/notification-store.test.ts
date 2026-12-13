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

import { mergeAnnouncementAcknowledgments } from './notification-store'

test('merges acknowledged and popup dismissal keys by reader', () => {
  const migrated = mergeAnnouncementAcknowledgments({
    acknowledged: {
      guest: ['id:1', 'hash:old'],
      'user:2': ['id:3'],
    },
    dismissedPopups: {
      guest: ['hash:old', 'id:4'],
      'user:5': ['id:6'],
    },
  })

  assert.deepEqual(migrated, {
    acknowledged: {
      guest: ['id:1', 'hash:old', 'id:4'],
      'user:2': ['id:3'],
      'user:5': ['id:6'],
    },
  })
})

test('ignores malformed persisted acknowledgment values', () => {
  assert.deepEqual(
    mergeAnnouncementAcknowledgments({
      acknowledged: { guest: ['id:1', 2] },
      dismissedPopups: null,
    }),
    { acknowledged: { guest: ['id:1'] } }
  )
})
