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
import { t } from 'i18next'

import {
  CC_SWITCH_APPS,
  type CCSwitchApp,
  type CCSwitchModelField,
} from './model-catalog'

const manualGuides: Record<CCSwitchApp, string> = {
  codex: '/docs/tools/codex#manual-config',
  dsh: '/docs/tools/deepseek-harness#manual-configuration',
  claude: '/docs/tools/claude-code#manual-configuration',
  gemini: '/docs/tools/gemini#manual',
  'claude-desktop': '/docs/tools/claude-desktop#manual-configuration',
  grokbuild: '/docs/tools/grok-build#manual-configuration',
  agy: '/docs/tools/antigravity-cli#manual-configuration',
  copilot: '/docs/tools/copilot-cli#manual-configuration',
  opencode: '/docs/tools/opencode#config',
  openclaw: '/docs/tools/openclaw#config',
  hermes: '/docs/tools/hermes#manual',
  pi: '/docs/tools/pi#manual-configuration',
  mcode: '/docs/tools/minimax-code#manual-configuration',
  kimi: '/docs/tools/kimi-code#manual-configuration',
  omp: '/docs/tools/oh-my-pi#manual-configuration',
  workbuddy: '/docs/tools/workbuddy#manual-configuration',
}

export function getManualGuide(app: CCSwitchApp): string {
  return manualGuides[app]
}

export function buildAgentInstructions(config: {
  app: CCSwitchApp
  serverAddress: string
  models: Partial<Record<CCSwitchModelField, string>>
}): string {
  const app = CC_SWITCH_APPS[config.app]
  const serverAddress = config.serverAddress.trim().replace(/\/+$/, '')
  const guide = getManualGuide(config.app).replace('#', '?raw=1#')
  const endpoint = serverAddress + app.endpointPath
  const protocol = {
    anthropic: 'Anthropic Messages',
    openai_chat: 'OpenAI Chat Completions',
    openai_responses: 'OpenAI Responses',
    gemini_native: 'Gemini Native',
  }[app.apiFormat]
  const settings: Record<string, string> = { endpoint, protocol }
  for (const { key } of app.modelFields) {
    const model = config.models[key]?.trim()
    if (model) settings[key] = model
  }

  return [
    t(
      'Configure {{client}} on this device using the settings below. Preserve other providers.',
      {
        client: app.label,
      }
    ),
    `${t('Setup guide')}: ${serverAddress}${guide}`,
    JSON.stringify(settings, null, 2),
    t(
      'Prompt me to enter the API key locally without displaying it in chat. Then verify the connection and report the result.'
    ),
  ].join('\n')
}
