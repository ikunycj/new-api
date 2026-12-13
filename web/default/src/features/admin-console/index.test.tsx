import assert from 'node:assert/strict'
import { test } from 'node:test'

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'

import dayjs from '@/lib/dayjs'

import { AdminConsole } from './index'
import type { AdminConsoleCoverage } from './types'

const walletStart = 1797091200
const walletEnd = walletStart + 3600

async function renderOverview(coverage: Partial<AdminConsoleCoverage>) {
  const i18n = createInstance()
  await i18n.init({ lng: 'zh', resources: { zh: { translation: {} } } })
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
      users: { total: 121, today: 5, active_today: 0 },
      revenue: { today: 125.21, order_count: 13 },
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

test('shows backfill progress and independently published wallet and account metrics', async () => {
  const cursor = walletStart - 2 * 86400
  const text = await renderOverview({
    status: 'pending',
    backfill_cursor: cursor,
    backfill_target: walletStart,
    correcting: true,
  })
  assert.ok(
    text.includes(`已处理至 ${dayjs.unix(cursor).format('YYYY-MM-DD HH:mm')}`)
  )
  assert.ok(
    text.includes(`目标 ${dayjs.unix(walletStart).format('YYYY-MM-DD HH:mm')}`)
  )
  assert.ok(text.includes('125.21订单数 13'))
  assert.ok(text.includes('新增用户+5活跃 -- / 总共 121'))
  assert.ok(text.includes('API 密钥15已用 -- / 启用 10'))
  assert.match(text, /请求--待更新/)
  assert.doesNotMatch(text, /修正中|预估净利润/)
})

test('keeps wallet orders visible when log coverage is missing', async () => {
  const text = await renderOverview({ status: 'missing' })
  assert.match(text, /订单数 13/)
  assert.match(text, /用户扣费--历史缺失/)
  assert.doesNotMatch(text, /历史日志回填中|预估净利润/)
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
