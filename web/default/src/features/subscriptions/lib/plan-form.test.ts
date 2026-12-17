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

import type { TFunction } from 'i18next'

import { parseQuotaFromDollars } from '@/lib/format'

import { subscriptionPlanSchema } from '../types'
import {
  formValuesToPlanPayload,
  getPlanFormSchema,
  PLAN_FORM_DEFAULTS,
  planToFormValues,
} from './plan-form'

const schema = getPlanFormSchema(((key: unknown) => String(key)) as TFunction)
const draft = {
  ...PLAN_FORM_DEFAULTS,
  title: 'Pro',
  pricing_group_id: 7,
  quota_5h: 20,
  quota_7d: 100,
}

test('subscription plan binding and both display limits round-trip through quota units', () => {
  const { plan } = formValuesToPlanPayload(schema.parse(draft))
  assert.equal(plan.pricing_group_id, 7)
  assert.equal(plan.quota_5h, parseQuotaFromDollars(20))
  assert.equal(plan.quota_7d, parseQuotaFromDollars(100))
  const edited = planToFormValues(
    subscriptionPlanSchema.parse({ ...plan, id: 9 })
  )
  assert.equal(edited.quota_5h, 20)
  assert.equal(edited.quota_7d, 100)
  assert.equal(edited.pricing_group_id, 7)
})

test('subscription plans require a group and reject invalid limits instead of granting unlimited usage', () => {
  assert.equal(
    schema.safeParse({ ...draft, pricing_group_id: 0 }).success,
    false
  )
  assert.equal(schema.safeParse({ ...draft, quota_7d: -1 }).success, false)
  assert.equal(
    schema.safeParse({ ...draft, quota_5h: Number.MIN_VALUE }).success,
    false
  )
  assert.equal(schema.safeParse({ ...draft, quota_5h: 0 }).success, true)
  assert.equal(schema.safeParse({ ...draft, quota_7d: 0 }).success, true)
})
