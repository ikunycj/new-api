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

import type { TFunction } from 'i18next'

import type { ApiKey } from '../types'
import {
  getApiKeyFormSchema,
  getApiKeyFormDefaultValues,
  transformApiKeyToFormDefaults,
  transformFormDataToPayload,
  type ApiKeyFormValues,
} from './api-key-form'

const identityT = ((key: unknown) => String(key)) as TFunction

function formValues(
  groupCandidates: string[],
  crossGroupRetry = true
): ApiKeyFormValues {
  return {
    name: 'routing-key',
    remain_quota_dollars: 10,
    expired_time: undefined,
    unlimited_quota: true,
    model_limits: null,
    allow_ips: '',
    group_candidates: groupCandidates,
    cross_group_retry: crossGroupRetry,
  }
}

function apiKey(overrides: Partial<ApiKey>): ApiKey {
  return {
    id: 1,
    key: 'sk-masked',
    status: 1,
    name: 'routing-key',
    created_time: 1,
    accessed_time: 0,
    expired_time: -1,
    remain_quota: 0,
    unlimited_quota: true,
    used_quota: 0,
    daily_tokens: 0,
    total_tokens: 0,
    daily_quota: 0,
    total_quota: 0,
    current_concurrency: 0,
    concurrency_degraded: false,
    model_limits_enabled: false,
    model_limits: '',
    allow_ips: '',
    group: '',
    group_candidates: [],
    cross_group_retry: false,
    ...overrides,
  }
}

describe('API key routing form mapping', () => {
  test('requires at least one model billing group', () => {
    const result = getApiKeyFormSchema(identityT).safeParse(formValues([]))

    assert.equal(result.success, false)
    if (result.success) return

    const groupIssue = result.error.issues.find(
      (issue) => issue.path[0] === 'group_candidates'
    )
    assert.equal(
      groupIssue?.message,
      'Please select at least one model billing group'
    )
  })

  test('allows up to sixteen model billing groups', () => {
    const maximumGroups = Array.from(
      { length: 16 },
      (_, index) => `group-${index}`
    )
    const accepted = getApiKeyFormSchema(identityT).safeParse(
      formValues(maximumGroups)
    )
    assert.equal(accepted.success, true)

    const rejected = getApiKeyFormSchema(identityT).safeParse(
      formValues([...maximumGroups, 'group-16'])
    )
    assert.equal(rejected.success, false)
    if (rejected.success) return

    const groupIssue = rejected.error.issues.find(
      (issue) => issue.path[0] === 'group_candidates'
    )
    assert.equal(groupIssue?.message, 'Select no more than {{count}} groups')
  })

  test('starts new keys without a default group', () => {
    const defaults = getApiKeyFormDefaultValues()

    assert.deepEqual(defaults.group_candidates, [])
    assert.equal(defaults.cross_group_retry, false)
  })

  test('defaults to all models and rejects an explicitly empty selection', () => {
    const values = {
      ...getApiKeyFormDefaultValues(),
      name: 'key',
      group_candidates: ['standard'],
    }
    const payload = transformFormDataToPayload(values)
    assert.equal(payload.model_limits_enabled, false)
    assert.equal(payload.model_limits, '')

    const result = getApiKeyFormSchema(identityT).safeParse({
      ...values,
      model_limits: [],
    })
    assert.equal(result.success, false)
    if (!result.success) {
      assert.deepEqual(result.error.issues[0]?.path, ['model_limits'])
    }
  })

  test('preserves the effective model permissions when editing a key', () => {
    const stored = apiKey({
      model_limits_enabled: true,
      model_limits: 'first,second',
    })
    const limited = transformApiKeyToFormDefaults(stored)
    assert.deepEqual(limited.model_limits, ['first', 'second'])
    const payload = transformFormDataToPayload(limited)
    assert.equal(payload.model_limits_enabled, true)
    assert.equal(payload.model_limits, 'first,second')

    const unlimited = transformApiKeyToFormDefaults({
      ...stored,
      model_limits_enabled: false,
    })
    assert.equal(unlimited.model_limits, null)
  })

  test('maps one selected group', () => {
    const fixed = transformFormDataToPayload(formValues(['openai-low'], true))

    assert.equal(fixed.group, 'openai-low')
    assert.deepEqual(fixed.group_candidates, ['openai-low'])
    assert.equal(fixed.cross_group_retry, false)
  })

  test('maps ordered groups and always enables cross-group continuation', () => {
    const ordered = transformFormDataToPayload(
      formValues(['openai-low', 'claude-low'], false)
    )

    assert.equal(ordered.group, 'auto')
    assert.deepEqual(ordered.group_candidates, ['openai-low', 'claude-low'])
    assert.equal(ordered.cross_group_retry, true)
  })

  test('uses the account group when the API key has no selected group', () => {
    const defaults = transformApiKeyToFormDefaults(
      apiKey({ group: '', group_candidates: [] }),
      'openai-low'
    )

    assert.deepEqual(defaults.group_candidates, ['openai-low'])
  })

  test('keeps candidate order when editing', () => {
    const defaults = transformApiKeyToFormDefaults(
      apiKey({
        group: 'auto',
        group_candidates: ['claude-low', 'openai-low'],
        cross_group_retry: false,
      })
    )
    assert.deepEqual(defaults.group_candidates, ['claude-low', 'openai-low'])
    assert.equal(defaults.cross_group_retry, true)

    const payload = transformFormDataToPayload(defaults)
    assert.deepEqual(payload.group_candidates, ['claude-low', 'openai-low'])
  })
})

test('mixed keys preserve routing order while the switch only prohibits mixed types', () => {
  const groups = {
    standard: { group_type: 'normal' },
    pro: { group_type: 'subscription' },
    plus: { group_type: 'subscription' },
  } as const
  const mixed = formValues(['pro', 'standard', 'plus'])
  const enabled = getApiKeyFormSchema(identityT, {
    groups,
    allowMixedGroups: true,
  })
  const disabled = getApiKeyFormSchema(identityT, {
    groups,
    allowMixedGroups: false,
  })
  assert.deepEqual(
    transformFormDataToPayload(enabled.parse(mixed)).group_candidates,
    ['pro', 'standard', 'plus']
  )
  assert.equal(disabled.safeParse(mixed).success, false)
  assert.equal(disabled.safeParse(formValues(['plus', 'pro'])).success, true)
})
