import assert from 'node:assert/strict'
import { test } from 'node:test'

import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'

import zh from '@/i18n/locales/zh.json'

import type { GetLogStatsResponse, LogStatistics } from '../types'
import { LogStatsBadges } from './common-logs-stats'

const i18n = createInstance()
await i18n.init({ lng: 'zh', resources: { zh } })

const stats: LogStatistics = {
  coverage: {
    available_from: 300,
    published_until: 900,
    complete: false,
    truncated: false,
    has_incidents: false,
  },
  quota: 0,
  rpm: 0,
  tpm: 0,
  cache_input_tokens: 100,
  cache_read_tokens: 0,
  cache_write_tokens: 0,
  cache_hit_requests: 0,
  cache_eligible_requests: 1,
  cache_hit_rate: 0,
}

function renderStats(result?: GetLogStatsResponse) {
  return renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <LogStatsBadges result={result} sensitiveVisible />
    </I18nextProvider>
  ).replaceAll(/<[^>]*>/g, '')
}

test('keeps zero usage visible without warning for the unpublished tail', () => {
  const text = renderStats({ success: true, data: stats })
  assert.match(text, /RPM0TPM0/)
  assert.match(text, /0\.0%/)
  assert.doesNotMatch(text, /部分覆盖|暂不可用/)
})

test('warns for expired details and capture incidents while keeping recorded usage', () => {
  for (const gap of [{ truncated: true }, { has_incidents: true }]) {
    const text = renderStats({
      success: true,
      data: { ...stats, rpm: 7, coverage: { ...stats.coverage, ...gap } },
    })
    assert.match(text, /RPM7/)
    assert.match(text, /部分覆盖/)
  }
})

test('failed or absent statistics cannot be mistaken for zero usage', () => {
  assert.equal(renderStats(), '用量暂不可用')
  assert.equal(renderStats({ success: true }), '用量暂不可用')
  assert.equal(renderStats({ success: false, data: stats }), '用量暂不可用')
})
