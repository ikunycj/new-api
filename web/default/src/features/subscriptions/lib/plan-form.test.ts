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

import i18next, { type TFunction } from 'i18next'

import { useSystemConfigStore } from '@/stores/system-config-store'

import { subscriptionPlanSchema } from '../types'
import { formatSubscriptionAmount } from './format'
import {
  formValuesToPlanPayload,
  getPlanFormSchema,
  groupLimitChoices,
  PLAN_FORM_DEFAULTS,
  planToFormValues,
} from './plan-form'

const schema = getPlanFormSchema(((key: unknown) => String(key)) as TFunction)
const draft = {
  ...PLAN_FORM_DEFAULTS,
  title: 'Pro',
  pricing_group_id: 7,
  quota_limits: [
    { scope: 'vendor', target: '7', quota_5h: 0, quota_7d: 300 },
    { scope: 'model', target: 'test-model', quota_5h: 3, quota_7d: 4 },
  ],
  price_quota: 9_995_001,
  total_amount: 1_428_571,
  quota_5h: 20,
  quota_7d: 10_000_000,
}

test('editing a plan across currencies keeps exact quota limits and the purchase price', async () => {
  const { config } = useSystemConfigStore.getState()
  await i18next.init({ lng: 'zhCN', resources: {} })
  try {
    useSystemConfigStore.setState({
      config: {
        ...config,
        currency: {
          ...config.currency,
          quotaDisplayType: 'CNY',
          usdExchangeRate: 7,
        },
      },
    })
    const { plan } = formValuesToPlanPayload(schema.parse(draft))
    assert.equal(plan.pricing_group_id, 7)
    assert.deepEqual(plan.quota_limits, draft.quota_limits)
    assert.equal(plan.total_amount, 1_428_571)
    assert.equal(plan.quota_5h, 20)
    assert.equal(plan.quota_7d, 10_000_000)
    assert.equal(plan.price_quota, 9_995_001)
    assert.match(formatSubscriptionAmount(plan.price_quota), /[¥￥]139[.,]93/)
    assert.match(formatSubscriptionAmount(1_428_571), /20[.,]00/)
    assert.match(formatSubscriptionAmount(20), /0[.,]00028/)
    await i18next.changeLanguage('en')
    assert.match(formatSubscriptionAmount(plan.price_quota), /\$19[.,]99/)
    assert.match(formatSubscriptionAmount(10_000_000), /20[.,]00/)
    useSystemConfigStore.setState({
      config: {
        ...config,
        currency: { ...config.currency, quotaDisplayType: 'TOKENS' },
      },
    })
    assert.equal(formatSubscriptionAmount(9_995_001), '9,995,001 Quota')
    const edited = planToFormValues(
      subscriptionPlanSchema.parse({ ...plan, id: 9 })
    )
    assert.deepEqual(edited, draft)
    assert.deepEqual(formValuesToPlanPayload(schema.parse(edited)).plan, plan)
  } finally {
    useSystemConfigStore.setState({ config })
  }
})

test('subscription plans require a group and reject invalid limits instead of granting unlimited usage', () => {
  assert.equal(
    schema.safeParse({ ...draft, pricing_group_id: 0 }).success,
    false
  )
  for (const quota_5h of [0, -1, 2.5, Number.MAX_SAFE_INTEGER + 1]) {
    assert.equal(
      schema.safeParse({
        ...draft,
        quota_limits: [{ ...draft.quota_limits[0], quota_5h, quota_7d: 0 }],
      }).success,
      false
    )
  }
  for (const field of ['price_quota', 'total_amount', 'quota_5h', 'quota_7d']) {
    for (const value of [
      -1,
      0.5,
      Number.MIN_VALUE,
      Number.MAX_SAFE_INTEGER + 1,
      Number.NaN,
      '',
    ]) {
      assert.equal(
        schema.safeParse({ ...draft, [field]: value }).success,
        false
      )
    }
    assert.equal(schema.safeParse({ ...draft, [field]: 0 }).success, true)
  }
})

test('a plan selects exactly one group and cannot define a second group-wide cap', () => {
  for (const pricing_group_id of [undefined, [7, 13], -3, 1.5]) {
    assert.equal(
      schema.safeParse({ ...draft, pricing_group_id }).success,
      false
    )
  }
  assert.equal(
    schema.safeParse({
      ...draft,
      quota_limits: [
        { scope: 'group', target: '7', quota_5h: 100, quota_7d: 0 },
      ],
    }).success,
    false
  )
  const { plan } = formValuesToPlanPayload(
    schema.parse({ ...draft, pricing_group_id: 13 })
  )
  assert.equal(plan.pricing_group_id, 13)
  assert.deepEqual(plan.quota_limits, draft.quota_limits)
})

test('changing a group only offers its vendors and models, including shared model names once', () => {
  const options = {
    vendors: [
      { id: 1, name: 'First' },
      { id: 2, name: 'Second' },
    ],
    models: [
      { group_id: 7, name: 'small', vendor_id: 1 },
      { group_id: 7, name: 'common', vendor_id: 2 },
      { group_id: 13, name: 'common', vendor_id: 2 },
    ],
  }
  assert.deepEqual(groupLimitChoices(options, 13), {
    vendor: [{ value: '2', label: 'Second' }],
    model: [{ value: 'common', label: 'common' }],
  })
  assert.deepEqual(
    groupLimitChoices(options, 7).vendor.map((option) => option.value),
    ['1', '2']
  )
})
