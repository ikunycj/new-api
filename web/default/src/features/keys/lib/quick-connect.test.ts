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
import { before, describe, test } from 'node:test'

import i18next from 'i18next'

import { CC_SWITCH_APPS, type CCSwitchApp } from './model-catalog'
import { buildAgentInstructions, getManualGuide } from './quick-connect'

describe('Quick connect', () => {
  before(async () => {
    await i18next.init({ lng: 'en', resources: {} })
  })

  const config = {
    serverAddress: 'https://api.example.org/',
    apiKey: 'sk-private',
    name: 'private-key-name',
    models: {
      model: ' main-model ',
      opusModel: 'large-model',
      sonnetModel: '',
    },
  }

  test('links to the Codex client setup and copies only its public settings', () => {
    assert.equal(getManualGuide('codex'), '/docs/tools/codex#manual-config')
    const prompt = buildAgentInstructions({ ...config, app: 'codex' })
    assert.ok(prompt.includes('Codex'))
    assert.ok(
      prompt.includes(
        'https://api.example.org/docs/tools/codex?raw=1#manual-config'
      )
    )
    assert.ok(prompt.includes('"endpoint": "https://api.example.org/v1"'))
    assert.ok(prompt.includes('OpenAI Responses'))
    assert.ok(prompt.includes('"model": "main-model"'))
    assert.doesNotMatch(prompt, /large-model|sk-private|private-key-name/)
  })

  test('uses the service root and selected model mappings for Claude Code', () => {
    const prompt = buildAgentInstructions({ ...config, app: 'claude' })
    assert.ok(
      prompt.includes(
        'https://api.example.org/docs/tools/claude-code?raw=1#manual-configuration'
      )
    )
    assert.ok(prompt.includes('"endpoint": "https://api.example.org"'))
    assert.ok(prompt.includes('"opusModel": "large-model"'))
    assert.doesNotMatch(prompt, /sonnetModel/)
  })

  test('links every client to a distinct manual and the same section in its raw guide', () => {
    const paths = new Set<string>()
    for (const app of Object.keys(CC_SWITCH_APPS) as CCSwitchApp[]) {
      const guide = getManualGuide(app)
      assert.match(guide, /^\/docs\/tools\/[a-z0-9-]+#[a-z0-9-]+$/, app)
      const [path, anchor] = guide.split('#')
      assert.ok(!paths.has(path), path)
      paths.add(path)
      const prompt = buildAgentInstructions({ ...config, app })
      assert.ok(
        prompt.includes(`https://api.example.org${path}?raw=1#${anchor}`),
        app
      )
      assert.doesNotMatch(prompt, /sk-private|private-key-name/)
    }
  })

  test('provides the dedicated guide and full chat endpoint for WorkBuddy', () => {
    const prompt = buildAgentInstructions({ ...config, app: 'workbuddy' })
    assert.ok(
      prompt.includes('/docs/tools/workbuddy?raw=1#manual-configuration')
    )
    assert.ok(prompt.includes('https://api.example.org/v1/chat/completions'))
  })
})
