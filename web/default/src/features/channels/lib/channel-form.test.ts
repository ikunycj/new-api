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

import i18next from 'i18next'

import zh from '@/i18n/locales/zh.json'

import { channelSchema, type Channel } from '../types'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  channelFormSchema,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
  transformFormDataToUpdatePayload,
} from './channel-form'

function channel(overrides: Partial<Channel> = {}): Channel {
  return channelSchema.parse({
    id: 42,
    type: 1,
    status: 1,
    name: 'primary',
    created_time: 1,
    test_time: 0,
    response_time: 0,
    balance_updated_time: 0,
    models: 'gpt-5.6-sol',
    test_model: 'gpt-5.6-sol',
    group: 'default',
    ...overrides,
  })
}

await i18next.init({ lng: 'zh', resources: { zh } })

describe('channel form API mapping', () => {
  test('saves inherited notes as empty while preserving an explicit URL', () => {
    const url = 'https://api.openai.com'
    const defaults = transformChannelToFormDefaults(
      channel({ tag: url, remark: url, tag_inherited: true })
    )
    defaults.base_url = 'https://example.test'
    const payload = transformFormDataToUpdatePayload(defaults, 42)
    assert.equal(payload.tag, '')
    assert.equal(payload.remark, url)
  })

  test('normalizes an invalid zero probe period and preserves zero routing values', () => {
    const defaults = transformChannelToFormDefaults(
      channel({
        probe_period_minutes: 0,
        price_multiplier: 0,
      })
    )

    assert.equal(defaults.probe_period_minutes, 5)
    assert.equal(defaults.price_multiplier, 0)
  })

  test('round-trips a per-request CNY cost without changing the channel multiplier', () => {
    const values = channelFormSchema.parse({
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'metered',
      models: 'image-model',
      group: ['default'],
      test_model: 'image-model',
      price_multiplier: 3,
      price_multiplier_auto_sync: false,
      price_multiplier_mode: 'count',
      price_per_request_cny: 0.005,
    })
    const created = transformFormDataToCreatePayload(values).channel
    const updated = transformFormDataToUpdatePayload(values, 42)
    const defaults = transformChannelToFormDefaults(
      channel({
        price_multiplier: 3,
        price_multiplier_mode: 'count',
        price_per_request_cny: 0.005,
      })
    )

    for (const payload of [created, updated]) {
      assert.equal(payload.price_multiplier_mode, 'count')
      assert.equal(payload.price_per_request_cny, 0.005)
      assert.equal(payload.price_multiplier, 3)
    }
    assert.equal(defaults.price_per_request_cny, 0.005)
  })

  test('requires a positive per-request cost when count mode is selected', () => {
    const values = {
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'metered',
      models: 'image-model',
      group: ['default'],
      test_model: 'image-model',
      price_multiplier_mode: 'count' as const,
    }

    assert.throws(() => channelFormSchema.parse(values), /单次扣费/)
    assert.throws(
      () =>
        channelFormSchema.parse({
          ...values,
          price_per_request_cny: 0,
        }),
      /单次扣费/
    )
  })

  test('round-trips an inherited upstream retry limit as null', () => {
    const defaults = transformChannelToFormDefaults(
      channel({ upstream_max_retries: null })
    )
    const parsed = channelFormSchema.parse(defaults)
    const payload = transformFormDataToUpdatePayload(parsed, 42)

    assert.equal(defaults.upstream_max_retries, null)
    assert.equal(payload.upstream_max_retries, null)
  })

  test('uses the default channel concurrency when it is not configured', () => {
    const defaults = transformChannelToFormDefaults(
      channel({ max_concurrency: null })
    )

    assert.equal(defaults.max_concurrency, 1000)
    const parsed = channelFormSchema.parse(defaults)
    const payload = transformFormDataToUpdatePayload(parsed, 42)
    assert.equal(payload.max_concurrency, 1000)
  })

  test('normalizes an invalid zero channel concurrency to the default', () => {
    const defaults = transformChannelToFormDefaults(
      channel({ max_concurrency: 0 })
    )

    assert.equal(defaults.max_concurrency, 1000)
  })

  test('uses the updated routing strategy defaults for new channels', () => {
    assert.deepEqual(
      {
        auto_ban: CHANNEL_FORM_DEFAULT_VALUES.auto_ban,
        notify_on_status_change:
          CHANNEL_FORM_DEFAULT_VALUES.notify_on_status_change,
        auto_probe_enabled: CHANNEL_FORM_DEFAULT_VALUES.auto_probe_enabled,
        probe_period_minutes: CHANNEL_FORM_DEFAULT_VALUES.probe_period_minutes,
        probe_random_delay_enabled:
          CHANNEL_FORM_DEFAULT_VALUES.probe_random_delay_enabled,
        probe_stream_enabled: CHANNEL_FORM_DEFAULT_VALUES.probe_stream_enabled,
        iq_probe_enabled: CHANNEL_FORM_DEFAULT_VALUES.iq_probe_enabled,
        iq_auto_disable_degraded:
          CHANNEL_FORM_DEFAULT_VALUES.iq_auto_disable_degraded,
        iq_probe_period_minutes:
          CHANNEL_FORM_DEFAULT_VALUES.iq_probe_period_minutes,
        iq_probe_sample_count:
          CHANNEL_FORM_DEFAULT_VALUES.iq_probe_sample_count,
        upstream_max_retries: CHANNEL_FORM_DEFAULT_VALUES.upstream_max_retries,
        max_concurrency: CHANNEL_FORM_DEFAULT_VALUES.max_concurrency,
        price_multiplier: CHANNEL_FORM_DEFAULT_VALUES.price_multiplier,
      },
      {
        auto_ban: 1,
        notify_on_status_change: false,
        auto_probe_enabled: true,
        probe_period_minutes: 5,
        probe_random_delay_enabled: true,
        probe_stream_enabled: true,
        iq_probe_enabled: true,
        iq_auto_disable_degraded: false,
        iq_probe_period_minutes: 180,
        iq_probe_sample_count: 3,
        upstream_max_retries: 0,
        max_concurrency: 1000,
        price_multiplier: 1,
      }
    )

    const createPayload = transformFormDataToCreatePayload(
      channelFormSchema.parse({
        ...CHANNEL_FORM_DEFAULT_VALUES,
        name: 'primary',
        models: 'gpt-5.6-sol',
        group: ['default'],
        test_model: 'gpt-5.6-sol',
      })
    ).channel
    assert.equal(createPayload.auto_ban, 1)
    assert.equal(createPayload.price_multiplier_auto_sync, true)
    assert.equal(createPayload.auto_probe_enabled, true)
    assert.equal(createPayload.probe_random_delay_enabled, true)
    assert.equal(createPayload.probe_stream_enabled, true)
    assert.equal(createPayload.iq_probe_enabled, true)
    assert.equal(createPayload.iq_auto_disable_degraded, false)
    assert.equal(createPayload.iq_probe_period_minutes, 180)
    assert.ok(createPayload.settings)
    const settings = JSON.parse(createPayload.settings)
    assert.equal(settings.upstream_model_update_check_enabled, true)
    assert.equal(settings.upstream_model_update_auto_sync_enabled, true)
    assert.equal(createPayload.iq_probe_sample_count, 3)

    const defaults = transformChannelToFormDefaults(
      channel({
        auto_ban: null,
        probe_period_minutes: undefined,
        probe_random_delay_enabled: undefined,
        probe_stream_enabled: undefined,
        max_concurrency: null,
      })
    )

    assert.equal(defaults.auto_ban, 0)
    assert.equal(defaults.notify_on_status_change, false)
    assert.equal(defaults.auto_probe_enabled, false)
    assert.equal(defaults.probe_period_minutes, 5)
    assert.equal(defaults.probe_random_delay_enabled, true)
    assert.equal(defaults.probe_stream_enabled, false)
    assert.equal(defaults.iq_probe_enabled, true)
    assert.equal(defaults.iq_auto_disable_degraded, false)
    assert.equal(defaults.iq_probe_period_minutes, 180)
    assert.equal(defaults.iq_probe_sample_count, 3)
    assert.equal(defaults.upstream_max_retries, 0)
    assert.equal(defaults.max_concurrency, 1000)
    assert.equal(defaults.price_multiplier, 1)
  })

  test('accepts channel responses that omit credentials', () => {
    const parsed = channel()

    assert.equal(parsed.key, undefined)
    assert.equal(transformChannelToFormDefaults(parsed).key, '')
  })

  test('preserves an explicitly disabled IQ probe setting', () => {
    assert.equal(
      transformChannelToFormDefaults(channel({ iq_probe_enabled: false }))
        .iq_probe_enabled,
      false
    )
  })

  test('preserves explicitly disabled random delay when saving a channel', () => {
    const defaults = transformChannelToFormDefaults(
      channel({ probe_random_delay_enabled: false })
    )
    assert.equal(defaults.probe_random_delay_enabled, false)

    const values = channelFormSchema.parse(defaults)
    const created = transformFormDataToCreatePayload(values).channel
    const updated = transformFormDataToUpdatePayload(values, 42)
    assert.equal(created.probe_random_delay_enabled, false)
    assert.equal(updated.probe_random_delay_enabled, false)
  })

  test('channel status notifications default off and round-trip the selection', () => {
    const defaults = transformChannelToFormDefaults(
      channel({ notify_on_status_change: null })
    )
    assert.equal(defaults.notify_on_status_change, false)

    const defaultPayload = channelFormSchema.parse(defaults)
    assert.equal(
      transformFormDataToCreatePayload(defaultPayload).channel
        .notify_on_status_change,
      false
    )
    assert.equal(
      transformFormDataToUpdatePayload(defaultPayload, 42)
        .notify_on_status_change,
      false
    )

    const enabled = transformChannelToFormDefaults(
      channel({ notify_on_status_change: true })
    )
    const enabledPayload = channelFormSchema.parse(enabled)
    assert.equal(
      transformFormDataToCreatePayload(enabledPayload).channel
        .notify_on_status_change,
      true
    )
    assert.equal(
      transformFormDataToUpdatePayload(enabledPayload, 42)
        .notify_on_status_change,
      true
    )
  })

  test('round-trips automatic channel disabling after a degraded IQ probe', () => {
    const values = channelFormSchema.parse({
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'primary',
      models: 'gpt-5.6-sol',
      group: ['default'],
      test_model: 'gpt-5.6-sol',
      iq_auto_disable_degraded: true,
    })

    assert.equal(
      transformFormDataToCreatePayload(values).channel.iq_auto_disable_degraded,
      true
    )
    assert.equal(
      transformFormDataToUpdatePayload(values, 42).iq_auto_disable_degraded,
      true
    )
    assert.equal(
      transformChannelToFormDefaults(
        channel({ iq_auto_disable_degraded: true })
      ).iq_auto_disable_degraded,
      true
    )
  })

  for (const enabled of [true, false]) {
    test(`自动探测为 ${enabled} 时使用单一开关保存且不改变业务自动禁用`, () => {
      const defaults = transformChannelToFormDefaults(
        channel({
          auto_probe_enabled: enabled,
          auto_ban: 0,
          probe_period_minutes: 3,
          probe_random_delay_enabled: true,
          probe_stream_enabled: true,
        })
      )
      const parsed = channelFormSchema.parse(defaults)
      const created = transformFormDataToCreatePayload(parsed).channel
      const updated = transformFormDataToUpdatePayload(parsed, 42)

      assert.equal(defaults.auto_probe_enabled, enabled)
      for (const payload of [created, updated]) {
        assert.equal(payload.auto_probe_enabled, enabled)
        assert.equal(payload.auto_ban, 0)
        assert.equal(Object.hasOwn(payload, 'probe_failure_auto_ban'), false)
        assert.equal(Object.hasOwn(payload, 'probe_success_auto_enable'), false)
        assert.equal(payload.probe_period_minutes, 3)
        assert.equal(payload.probe_random_delay_enabled, true)
        assert.equal(payload.probe_stream_enabled, true)
      }
    })
  }

  test('requires a configured test model', () => {
    const defaults = transformChannelToFormDefaults(channel())
    defaults.test_model = ''

    assert.throws(
      () => channelFormSchema.parse(defaults),
      /Test model is required/
    )
  })
})
