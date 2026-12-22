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

import { createInstance } from 'i18next'
import type { ComponentProps } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider } from 'react-i18next'

import zh from '@/i18n/locales/zh.json'

import { DefaultIQTestSection } from './default-iq-test-section'

async function renderSection(
  overrides: Partial<ComponentProps<typeof DefaultIQTestSection>>
) {
  const i18n = createInstance()
  await i18n.init({ lng: 'zh', resources: { zh } })
  return renderToStaticMarkup(
    <I18nextProvider i18n={i18n}>
      <DefaultIQTestSection
        groupId={12}
        groupName='Example'
        enabled={false}
        onEnabledChange={() => {}}
        scheduled={false}
        models={['chat-model']}
        modelsStatus='success'
        draft={null}
        running={null}
        onRun={() => {}}
        {...overrides}
      />
    </I18nextProvider>
  )
}

test('new groups offer the display switch and explain why a test needs a saved group', async () => {
  const html = await renderSection({ groupId: 0 })
  assert.match(html, /默认智商记录/)
  assert.match(html, /aria-checked="false"/)
  assert.match(html, /保存分组并关联渠道/)
  assert.doesNotMatch(html, /鹈鹕测试|指纹测试/)
})

test('an unscheduled group can run both engines and preview a draft before publishing', async () => {
  const draft = {
    id: 21,
    engine: 'fingerprint',
    model: 'chat-model',
    status: 'success',
    completed_at: 1790000000,
    analysis: { decision: 'scored', probability: 0.928 },
  } as const
  const html = await renderSection({ enabled: true, draft })
  assert.match(html, /aria-checked="true"/)
  assert.match(html, /鹈鹕测试/)
  assert.match(html, /指纹测试/)
  assert.ok(html.includes('92.8%'))
  assert.ok(
    html.includes(zh.translation['Save the group to publish this result.'])
  )
  assert.match(html, /启用定时测试/)
  const hidden = await renderSection({ enabled: false, draft })
  assert.ok(hidden.includes('92.8%'))
  assert.ok(
    !hidden.includes(zh.translation['Save the group to publish this result.'])
  )
  assert.doesNotMatch(hidden, /启用定时测试/)
})
