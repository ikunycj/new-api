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
import { test } from 'node:test'

import { userSubscriptionSchema } from '../types'
import { subscriptionAvailability } from './availability'

const sub = userSubscriptionSchema.parse({
  id: 1,
  user_id: 2,
  plan_id: 3,
  status: 'active',
  start_time: 1,
  end_time: 999,
  amount_total: 0,
  amount_used: 100,
  quota_5h: 200,
  used_5h: 100,
  reset_5h_at: 50,
  quota_7d: 500,
  used_7d: 200,
  reset_7d_at: 90,
  quota_limits: [
    {
      scope: 'vendor',
      target: '2',
      quota_5h: 0,
      used_5h: 0,
      quota_7d: 40,
      used_7d: 41,
    },
    {
      scope: 'model',
      target: 'large',
      quota_5h: 15,
      used_5h: 15,
      quota_7d: 100,
      used_7d: 20,
    },
  ],
  available_models: [
    { name: 'small', vendor_id: 7, group_id: 7 },
    { name: 'large', vendor_id: 7, group_id: 7 },
    { name: 'special', vendor_id: 2, group_id: 7 },
    { name: 'fast', vendor_id: 2, group_id: 7 },
  ],
})

test('a vendor limit blocks all its models and a model limit leaves its siblings available', () => {
  const status = subscriptionAvailability(sub, 40)
  assert.deepEqual(status.overall, { short: 50, week: 60 })
  assert.deepEqual(
    status.models.filter((m) => m.available).map((m) => m.name),
    ['small']
  )
  assert.equal(status.limits[0].short, null)
})

test('the plan only recovers once all exhausted windows and the total quota have reset', () => {
  const capped = {
    ...sub,
    amount_total: 100,
    quota_5h: 100,
    quota_7d: 200,
    next_reset_time: 60,
  }
  assert.equal(subscriptionAvailability(capped, 40).planResetAt, 90)
  const status = subscriptionAvailability(capped, 60)
  assert.equal(status.total, 100)
  assert.equal(status.planBlocked, true)
  assert.equal(subscriptionAvailability(capped, 90).planBlocked, false)
  assert.equal(
    subscriptionAvailability({ ...capped, next_reset_time: 0 }, 40).planResetAt,
    0
  )
})

test('only elapsed windows are restored and the total quota still applies', () => {
  const status = subscriptionAvailability(sub, 50)
  assert.deepEqual(status.overall, { short: 100, week: 60 })
  assert.deepEqual(
    status.models.filter((m) => m.available).map((m) => m.name),
    ['small', 'large']
  )
  assert.equal(subscriptionAvailability(sub, 90).exhausted.length, 0)
  for (const cap of [
    { amount_total: 100 },
    { quota_5h: 100 },
    { quota_7d: 200 },
  ]) {
    assert.equal(
      subscriptionAvailability({ ...sub, ...cap }, 40).models.some(
        (m) => m.available
      ),
      false
    )
  }
})
