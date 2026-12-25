import assert from 'node:assert/strict'
import { afterEach, beforeEach, describe, test } from 'node:test'

import i18next from 'i18next'

import { useSystemConfigStore } from '@/stores/system-config-store'

import { formatBalanceUsage } from './stats'

const original = useSystemConfigStore.getState()
const currency = {
  ...original.config.currency,
  quotaPerUnit: 500_000,
  usdExchangeRate: 7,
}

describe('daily balance comparison', () => {
  beforeEach(async () => {
    await i18next.init({ lng: 'en', resources: {} })
    useSystemConfigStore.setState({
      config: { ...original.config, currency },
    })
  })

  afterEach(() => {
    useSystemConfigStore.setState(original)
  })

  test('converts both amounts once and keeps the discount across currencies', async () => {
    const usage = { wallet_quota: 640_000, official_quota: 12_800_000 }
    assert.deepEqual(formatBalanceUsage(usage), {
      spent: '$1.28',
      savings: { official: '$25.60', amount: '$24.32', percent: '95%' },
    })
    await i18next.changeLanguage('zhCN')
    assert.deepEqual(formatBalanceUsage(usage), {
      spent: '¥8.96',
      savings: { official: '¥179.20', amount: '¥170.24', percent: '95%' },
    })
  })

  test('distinguishes missing data from zero and hides unreliable savings', () => {
    assert.deepEqual(formatBalanceUsage(), { spent: '-' })
    assert.deepEqual(formatBalanceUsage({ wallet_quota: 0 }), {
      spent: '$0.00',
    })
    for (const official_quota of [undefined, 0, 250_000, 500_000, 500_500]) {
      assert.deepEqual(
        formatBalanceUsage({ wallet_quota: 500_000, official_quota }),
        {
          spent: '$1.00',
        }
      )
    }
    useSystemConfigStore.setState({
      config: {
        ...original.config,
        currency: { ...currency, quotaDisplayType: 'TOKENS' },
      },
    })
    assert.deepEqual(
      formatBalanceUsage({ wallet_quota: 50, official_quota: 1_000_000 }),
      {
        spent: '50',
      }
    )
  })

  test('keeps small charges visible without claiming 100% savings', () => {
    assert.deepEqual(
      formatBalanceUsage({ wallet_quota: 1, official_quota: 5000 }),
      {
        spent: '$0.000002',
        savings: { official: '$0.01', amount: '$0.009998', percent: '>99%' },
      }
    )
  })
})
