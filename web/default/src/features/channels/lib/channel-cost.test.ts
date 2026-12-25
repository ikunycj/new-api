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

import i18next from 'i18next'

import zh from '@/i18n/locales/zh.json'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { channelSchema, type Channel } from '../types'
import { formatChannelCostQuota } from './channel-cost'
import {
  aggregateChannelsByTag,
  formatDailyCacheHitRate,
} from './channel-utils'

const originalConfig = useSystemConfigStore.getState().config

afterEach(() => {
  useSystemConfigStore.setState({ config: originalConfig })
})

function channel(overrides: Partial<Channel>): Channel {
  return channelSchema.parse({
    id: 1,
    type: 1,
    status: 1,
    name: 'upstream',
    created_time: 1,
    test_time: 0,
    response_time: 0,
    balance_updated_time: 0,
    tag: 'provider',
    ...overrides,
  })
}

await i18next.init({ lng: 'zh', resources: { zh } })

test('procurement quota follows the selected display currency exactly once', async () => {
  useSystemConfigStore.setState({
    config: {
      ...originalConfig,
      currency: {
        ...originalConfig.currency,
        quotaDisplayType: 'USD',
        quotaPerUnit: 500_000,
        usdExchangeRate: 7,
      },
    },
  })
  await i18next.changeLanguage('en')
  assert.equal(formatChannelCostQuota(250_000, 'en-US'), '$0.5')
  await i18next.changeLanguage('zh')
  assert.equal(formatChannelCostQuota(250_000, 'en-US'), '¥3.5')
})

test('missing or invalid cost is distinct from a confirmed zero cost', () => {
  assert.equal(formatChannelCostQuota(0, 'en-US'), '¥0')
  for (const amount of [null, Number.NaN, Infinity, -1]) {
    assert.equal(formatChannelCostQuota(amount, 'en-US'), '无法估算')
  }
})

test('tags sum procurement cost across both credit modes without converting again', () => {
  const rows = aggregateChannelsByTag([
    channel({
      daily_cost_quota: 5,
      daily_tokens: 100,
      price_multiplier_mode: 'usd',
    }),
    channel({
      id: 2,
      daily_cost_quota: 35,
      daily_tokens: 300,
      price_multiplier_mode: 'cny',
    }),
    channel({ id: 3, tag: 'another provider', daily_cost_quota: 99 }),
  ])
  assert.equal(rows.length, 2)
  assert.equal(rows[0].daily_cost_quota, 40)
  assert.equal(rows[0].daily_tokens, 400)
})

test('tags flag historical estimates regardless of channel order', () => {
  const range = { daily_from: 86400, until: 87300, daily_partial: false }
  const current = channel({ usage_coverage: range, daily_cost_quota: 10 })
  const historical = channel({
    id: 2,
    daily_cost_quota: 15,
    usage_coverage: { ...range, cost_backfilled: true },
  })
  for (const children of [
    [current, historical],
    [historical, current],
  ]) {
    const [tag] = aggregateChannelsByTag(children)
    assert.equal(tag.usage_coverage?.cost_backfilled, true)
    assert.equal(tag.daily_cost_quota, 25)
    assert.equal(current.usage_coverage?.cost_backfilled, undefined)
  }
})

test('unknown cost does not hide daily usage for a tag', () => {
  const complete = channel({ daily_cost_quota: 5, daily_tokens: 23 })
  const incomplete = channel({
    id: 2,
    daily_cost_quota: null,
    daily_tokens: 17,
  })
  for (const children of [
    [complete, incomplete],
    [incomplete, complete],
  ]) {
    const [tag] = aggregateChannelsByTag(children)
    assert.equal(tag.daily_cost_quota, null)
    assert.equal(tag.daily_tokens, 40)
  }
})

test('daily cache hit rate uses the sum of eligible input tokens for a tag', () => {
  const hit = channel({
    daily_cache_input_tokens: 5,
    daily_cache_read_tokens: 5,
  })
  const miss = channel({
    id: 2,
    daily_cache_input_tokens: 15,
    daily_cache_read_tokens: 0,
  })
  const unmeasured = channel({
    id: 3,
    daily_tokens: 90,
    daily_cache_input_tokens: 0,
    daily_cache_read_tokens: 0,
  })
  assert.equal(formatDailyCacheHitRate(miss), '0%')
  assert.equal(formatDailyCacheHitRate(unmeasured), '--')
  assert.equal(formatDailyCacheHitRate(channel({})), '--')
  const [tag] = aggregateChannelsByTag([hit, miss, unmeasured])
  assert.equal(formatDailyCacheHitRate(tag), '25%')
})

test('tag totals keep the reported values and flag gaps without changing children', () => {
  const range = { daily_from: 86400, until: 87300 }
  const first = channel({
    daily_tokens: 12,
    usage_coverage: { ...range, daily_partial: false },
  })
  const second = channel({
    id: 2,
    daily_tokens: 17,
    usage_coverage: { ...range, daily_partial: true },
  })
  for (const children of [
    [first, second],
    [second, first],
  ]) {
    const [tag] = aggregateChannelsByTag(children)
    assert.deepEqual(tag.usage_coverage, {
      ...range,
      daily_partial: true,
    })
    assert.equal(tag.daily_tokens, 29)
    assert.equal(first.usage_coverage?.daily_partial, false)
  }
})

test('tags weight 24-hour probe and TTFT metrics by their own sample counts', () => {
  const first = channel({
    last_test_time: 30,
    last_test_ttft_at_ms: 10000,
    last_test_ttft_ms: 50,
    last_24h_probe_success_rate: 100,
    last_24h_probe_sample_count: 1,
    last_24h_average_ttft_ms: 100,
    last_24h_ttft_sample_count: 9,
  })
  const second = channel({
    id: 2,
    last_test_time: 20,
    last_test_ttft_at_ms: 20000,
    last_test_ttft_ms: 200,
    last_24h_probe_success_rate: 0,
    last_24h_probe_sample_count: 3,
    last_24h_average_ttft_ms: 500,
    last_24h_ttft_sample_count: 1,
  })
  for (const children of [
    [first, second],
    [second, first],
  ]) {
    const [tag] = aggregateChannelsByTag([...children, channel({ id: 3 })])
    assert.equal(tag.last_24h_probe_success_rate, 25)
    assert.equal(tag.last_24h_probe_sample_count, 4)
    assert.equal(tag.last_24h_average_ttft_ms, 140)
    assert.equal(tag.last_24h_ttft_sample_count, 10)
    assert.equal(tag.last_test_time, 30)
    assert.equal(tag.last_test_ttft_at_ms, 20000)
    assert.equal(tag.last_test_ttft_ms, 200)
  }
})
