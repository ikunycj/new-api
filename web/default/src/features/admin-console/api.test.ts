import assert from 'node:assert/strict'
import { test } from 'node:test'

import i18next from 'i18next'

import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'

import { getAdminConsoleStats } from './api'

await i18next.init({ lng: 'zh', resources: { zh } })

test('rejects a successful overview without coverage before it enters the query cache', async () => {
  const originalGet = api.get
  try {
    api.get = (async () => ({
      data: { success: true, data: { quota: { total: 400 } } },
    })) as typeof api.get

    await assert.rejects(
      getAdminConsoleStats({ start_timestamp: 100, end_timestamp: 199 }),
      /覆盖状态/
    )
  } finally {
    api.get = originalGet
  }
})
