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

const manualGuides: Partial<Record<CCSwitchApp, string>> = {
  claude: '/docs/tools/claude-code#manual-configuration',
  codex: '/docs/tools/codex#manual-config',
  gemini: '/docs/tools/gemini#manual',
  opencode: '/docs/tools/opencode#config',
  openclaw: '/docs/tools/openclaw#config',
  hermes: '/docs/tools/hermes#manual',
}

export function getManualGuide(app: CCSwitchApp): string {
  return manualGuides[app] ?? '/docs/integrations#prepare'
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
