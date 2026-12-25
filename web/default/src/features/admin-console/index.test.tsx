import assert from 'node:assert/strict'
import { test } from 'node:test'

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'

import en from '@/i18n/locales/en.json'
import zh from '@/i18n/locales/zh.json'

import { AdminConsole } from './index'
import type { AdminConsoleCoverage } from './types'

const walletStart = 1797091200
const walletEnd = walletStart + 3600

async function renderOverview(
  coverage: Partial<AdminConsoleCoverage>,
  lng = 'zh',
  performance = {}
) {
  const i18n = createInstance()
  await i18n.init({ lng, resources: { en, zh } })
  const client = new QueryClient()
  client.setQueryDefaults(['admin-console-stats'], {
    initialData: {
      coverage: {
        start: 0,
        end: 0,
        wallet_start: walletStart,
        wallet_end: walletEnd,
        accounts_at: walletEnd,
        ...coverage,
      },
      api_keys: { total: 15, enabled: 10, active: 0 },
      channels: { total: 2, enabled: 2, auto_disabled: 0, disabled: 0 },
      performance,
      tokens: { total: 512, cache_hit_rate: null },
      requests: { success: 17, failed: 2 },
      net_quota: 400,
      users: { total: 121, new: 5, active: 3 },
      revenue: { amount: 125.21, order_count: 13 },
    },
  })
  const html = renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider client={client}>
        <AdminConsole />
      </QueryClientProvider>
    </I18nextProvider>
  )
  return html.replaceAll(/<[^>]*>/g, '')
}

test('renders the English admin overview with translated metrics and coverage', async () => {
  const text = await renderOverview({ status: 'pending' }, 'en')
  assert.match(text, /Admin console/)
  assert.match(text, /Usage update pending/)
  assert.match(text, /Orders 13/)
  assert.doesNotMatch(text, /\p{Script=Han}/u)
})

test('shows independently sampled wallet and account metrics while usage is pending', async () => {
  const text = await renderOverview({ status: 'pending' })
  assert.match(text, /用量待更新/)
  assert.ok(text.includes('125.21订单数 13'))
  assert.ok(text.includes('新增用户+5活跃 -- / 总共 121'))
  assert.ok(text.includes('API 密钥15已用 -- / 启用 10'))
  assert.match(text, /请求--待更新/)
  assert.doesNotMatch(text, /修正中|预估净利润/)
})

test('keeps wallet orders visible when log coverage is missing', async () => {
  const text = await renderOverview({ status: 'missing' })
  assert.match(text, /订单数 13/)
  assert.match(text, /渠道2启用 2/)
  assert.match(text, /用户净扣费--未覆盖/)
  assert.doesNotMatch(text, /历史日志回填中|预估净利润/)
})

test('a log database outage is distinct from a period before collection started', async () => {
  const text = await renderOverview({ status: 'unavailable' })
  assert.match(text, /用量暂不可用/)
  assert.match(text, /用户净扣费--暂不可用/)
  assert.match(text, /渠道2启用 2/)
  assert.match(text, /订单数 13/)
  assert.doesNotMatch(text, /未覆盖|历史缺失/)
})

test('shows account totals without claiming a wallet or signup interval', async () => {
  const text = await renderOverview({
    status: 'pending',
    wallet_start: 0,
    wallet_end: 0,
  })
  assert.match(text, /钱包收入--待更新/)
  assert.ok(text.includes('新增用户--活跃 -- / 总共 121'))
  assert.doesNotMatch(text, /订单数|钱包与新增用户/)
})

test('shows average response time without zero percentiles after log expiry', async () => {
  const text = await renderOverview(
    {
      status: 'partial',
      start: walletStart,
      end: walletEnd,
      performance_available: false,
    },
    'en',
    { average_response_seconds: 2, load_seconds: 3600 }
  )
  assert.match(text, /Average response time2.00 sHistorical percentile --/)
  assert.doesNotMatch(text, /P50 0/)
})

test('retains trusted totals without presenting incomplete metrics as zero', async () => {
  const text = await renderOverview({
    status: 'partial',
    start: walletStart - 2 * 86400,
    end: walletEnd,
    incidents: [
      {
        channel_id: 17,
        start_at: walletStart - 86400,
        end_at: walletStart,
        reason: 'write_failed',
      },
    ],
  })
  assert.match(text, /渠道 #17.*采集异常/)
  assert.ok(text.includes('请求19成功 17 / 失败 2'))
  assert.match(text, /平均响应--无耗时样本/)
  assert.match(text, /缓存命中 --/)
  assert.match(text, /活跃 3/)
  assert.match(text, /订单数 13/)
})
