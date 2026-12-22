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

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createInstance } from 'i18next'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'

import { savePersonalGroupIQResult } from '@/features/channel-monitors/hooks/use-personal-group-iq-result'
import type { GroupStatusMonitor } from '@/features/channel-monitors/types'
import zh from '@/i18n/locales/zh.json'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { PerformanceHealthGroups } from './performance-health-groups'
import { PerformanceHealthPanel } from './performance-health-panel'

const monitor: GroupStatusMonitor = {
  id: 42,
  pricing_group: '7',
  logo_type: 1,
  test_model: 'chat-model',
  test_models: ['chat-model'],
  can_test: true,
  user_test_available_at: null,
  interval_seconds: 60,
  status: 'success',
  latest_latency_ms: 215,
  last_checked_at: null,
  next_check_at: null,
  availability_24h: 99.5,
  availability_7d: 99,
  availability_30d: 97,
  recent_results: [],
  latest_iq_test: null,
}

test('a personal IQ result overrides the group default only until it expires', async () => {
  const i18n = createInstance()
  await i18n.init({ lng: 'zh', resources: { zh } })
  const now = Math.floor(Date.now() / 1000)
  const client = new QueryClient()
  const { auth } = useAuthStore.getInitialState()
  const previous = auth.user
  const storage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  const published = {
    id: 140,
    engine: 'fingerprint',
    model: 'shared-model',
    completed_at: now,
    status: 'success',
    analysis: { decision: 'scored', prediction: 'Shared', probability: 0.87 },
  } as const
  const render = () =>
    renderToStaticMarkup(
      <I18nextProvider i18n={i18n}>
        <QueryClientProvider client={client}>
          <PerformanceHealthGroups
            monitors={[{ ...monitor, latest_iq_test: published }]}
            layout='cards'
            groupLabels={{}}
            periodHours={24}
          />
        </QueryClientProvider>
      </I18nextProvider>
    )
  try {
    auth.user = { id: 1, username: 'viewer', role: ROLE.USER }
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      value: { getItem: () => null, setItem: () => {} },
    })
    assert.match(render(), /默认.*shared-model/)
    const personal = {
      ...published,
      id: 0,
      model: 'personal-model',
      completed_at: now - 60,
    }
    savePersonalGroupIQResult(client, 1, monitor.id, personal)
    const overridden = render()
    assert.match(overridden, /个人.*personal-model/)
    assert.doesNotMatch(overridden, /shared-model/)
    savePersonalGroupIQResult(client, 1, monitor.id, {
      ...personal,
      completed_at: now - 30 * 86400,
    })
    assert.match(render(), /默认.*shared-model/)
  } finally {
    auth.user = previous
    if (storage) Object.defineProperty(globalThis, 'localStorage', storage)
    else Reflect.deleteProperty(globalThis, 'localStorage')
    client.clear()
  }
})

for (const role of [ROLE.USER, ROLE.ADMIN]) {
  test(`health shows the permitted group's name, tags and description for role ${role}`, async () => {
    const i18n = createInstance()
    await i18n.init({ lng: 'zh', resources: { zh } })
    const client = new QueryClient()
    const tags = [{ id: 1, name: '长上下文', color: 'blue' }]
    client.setQueryData(
      ['group-status', 1],
      [{ ...monitor, id: 41, pricing_group: '6', can_test: false }, monitor]
    )
    client.setQueryData(['pricing-groups'], {
      success: true,
      display_names: { '6': '隐藏分组', '7': '通用组' },
      group_tags: { '7': tags },
      group_remarks: { '6': '隐藏说明', '7': '管理员目录说明' },
    })
    client.setQueryData(['user-groups', 1], {
      success: true,
      data: {
        '6': { desc: '隐藏分组', remark: '隐藏说明' },
        '7': { desc: '通用组', tags, remark: '用户目录说明' },
      },
    })

    // Zustand reads the initial snapshot during server rendering.
    const { auth } = useAuthStore.getInitialState()
    const previous = auth.user
    try {
      auth.user = { id: 1, username: 'viewer', role }
      const html = renderToStaticMarkup(
        <I18nextProvider i18n={i18n}>
          <QueryClientProvider client={client}>
            <PerformanceHealthPanel />
          </QueryClientProvider>
        </I18nextProvider>
      )
      const text = html.replaceAll(/<[^>]*>/g, '')
      assert.match(text, /通用组.*长上下文/)
      assert.ok(
        text.includes(role === ROLE.ADMIN ? '管理员目录说明' : '用户目录说明')
      )
      assert.doesNotMatch(text, /隐藏分组|隐藏说明/)
      assert.match(text, /99\.50%.*215 ms.*chat-model/)
    } finally {
      auth.user = previous
      client.clear()
    }
  })
}
