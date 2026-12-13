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
import { z } from 'zod'

import { api } from '@/lib/api'
import { sortModelsByRank } from '@/lib/model-sort'

import type { CCSwitchUsageAuthorization } from './lib/cc-switch-import'
import {
  apiKeySchema,
  type ApiKey,
  type ApiResponse,
  type GetApiKeysParams,
  type GetApiKeysResponse,
  type SearchApiKeysParams,
  type ApiKeyFormData,
} from './types'

function normalizeApiKey(value: unknown): ApiKey {
  return apiKeySchema.parse(value)
}

function normalizeApiKeysResponse(
  response: GetApiKeysResponse
): GetApiKeysResponse {
  if (!response.data) return response

  return {
    ...response,
    data: {
      ...response.data,
      items: response.data.items.map(normalizeApiKey),
    },
  }
}

function normalizeApiKeyResponse(
  response: ApiResponse<ApiKey>
): ApiResponse<ApiKey> {
  if (!response.data) return response

  return {
    ...response,
    data: normalizeApiKey(response.data),
  }
}

const API_KEY_TEST_ENDPOINTS = [
  'openai',
  'openai-response',
  'openai-response-compact',
  'anthropic',
  'gemini',
  'jina-rerank',
  'image-generation',
  'embeddings',
] as const

const API_KEY_MODEL_ENDPOINTS = [
  ...API_KEY_TEST_ENDPOINTS,
  'openai-video',
] as const
const API_KEY_TEST_ENDPOINT_SET = new Set<string>(API_KEY_TEST_ENDPOINTS)
const API_KEY_MODEL_ENDPOINT_SET = new Set<string>(API_KEY_MODEL_ENDPOINTS)
const MODEL_LIST_TIMEOUT_MS = 15_000
const RESPONSE_PREVIEW_MAX_LENGTH = 240

export type ApiKeyTestEndpoint = (typeof API_KEY_TEST_ENDPOINTS)[number]
export type ApiKeyTestShell = 'posix' | 'powershell' | 'cmd'
export type ApiKeyTestScenario =
  | { mode: 'availability' }
  | { mode: 'pelican' }
  | { mode: 'fingerprint'; prompt: string; expected_count: number }
export type ApiKeyTestMode = ApiKeyTestScenario['mode']

type ApiKeyFingerprintResult = {
  prediction: string
  decision: string
  confidence?: number
}
export type ApiKeyModelEndpoint = (typeof API_KEY_MODEL_ENDPOINTS)[number]

export type ApiKeyModel = {
  id: string
  ownedBy?: string
  supportedEndpointTypes: ApiKeyModelEndpoint[]
}

export function isApiKeyTestEndpoint(
  endpointType: ApiKeyModelEndpoint
): endpointType is ApiKeyTestEndpoint {
  return API_KEY_TEST_ENDPOINT_SET.has(endpointType)
}

export function getApiKeyTestModels(
  models: ApiKeyModel[],
  recommendedModels: readonly string[]
): ApiKeyModel[] {
  const testable = models.filter((model) =>
    model.supportedEndpointTypes.some(isApiKeyTestEndpoint)
  )
  return sortModelsByRank(testable, recommendedModels, (model) => model.id)
}

export type ApiKeyRequestFailureKind =
  | 'api'
  | 'invalid-response'
  | 'network'
  | 'timeout'

type ApiKeyRequestFailure = {
  success: false
  failureKind: ApiKeyRequestFailureKind
  message?: string
  requestId?: string
  responseTime?: number
  status?: number
}

export type ApiKeyModelsResult =
  | { success: true; models: ApiKeyModel[] }
  | ApiKeyRequestFailure

export type ApiKeyModelTestResult =
  | {
      success: true
      endpointPath: string
      endpointType: ApiKeyTestEndpoint
      preview?: string
      fingerprint?: ApiKeyFingerprintResult
      pelicanHtml?: string
      requestId?: string
      responseTime: number
    }
  | (ApiKeyRequestFailure & {
      endpointPath: string
      endpointType: ApiKeyTestEndpoint
    })

type ApiKeyHttpSuccess = {
  success: true
  payload: unknown
  requestId?: string
  responseTime: number
  status: number
}

type ApiKeyTestRequest = {
  body: unknown
  endpointPath: string
  headers?: Record<string, string>
  url: URL
}

const STREAMABLE_API_KEY_TEST_ENDPOINTS = new Set<ApiKeyTestEndpoint>([
  'openai',
  'openai-response',
  'anthropic',
  'gemini',
])

export function supportsApiKeyTestMode(
  endpoint: ApiKeyTestEndpoint,
  mode: ApiKeyTestMode
): boolean {
  return (
    mode === 'availability' || STREAMABLE_API_KEY_TEST_ENDPOINTS.has(endpoint)
  )
}

function asRecord(value: unknown): Record<string, unknown> | null {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null
  return value as Record<string, unknown>
}

function getApiErrorMessage(payload: unknown): string | undefined {
  const record = asRecord(payload)
  if (!record) return undefined

  const error = record.error
  if (typeof error === 'string' && error.trim()) return error.trim()

  const errorRecord = asRecord(error)
  if (typeof errorRecord?.message === 'string' && errorRecord.message.trim()) {
    return errorRecord.message.trim()
  }

  if (typeof record.message === 'string' && record.message.trim()) {
    return record.message.trim()
  }

  return undefined
}

function getRequestId(response: Response): string | undefined {
  for (const header of [
    'x-oneapi-request-id',
    'x-request-id',
    'request-id',
    'openai-request-id',
    'cf-ray',
  ]) {
    const value = response.headers.get(header)?.trim()
    if (value) return value
  }

  return undefined
}

async function requestApiKeyEndpoint(
  url: URL,
  init: RequestInit
): Promise<ApiKeyHttpSuccess | ApiKeyRequestFailure> {
  const startedAt = performance.now()

  try {
    const response = await fetch(url, {
      ...init,
      credentials: 'omit',
      cache: 'no-store',
      redirect: 'error',
    })
    const payload = await response.json().catch(() => null)
    const responseTime = Math.max(1, Math.round(performance.now() - startedAt))
    const requestId = getRequestId(response)
    const payloadRecord = asRecord(payload)
    const hasBusinessError =
      payloadRecord?.success === false || payloadRecord?.error != null

    if (!response.ok || hasBusinessError) {
      return {
        success: false,
        failureKind: 'api',
        message:
          getApiErrorMessage(payload) ||
          (response.ok ? undefined : `HTTP ${response.status}`),
        requestId,
        responseTime,
        status: response.status,
      }
    }

    if (payload === null) {
      return {
        success: false,
        failureKind: 'invalid-response',
        requestId,
        responseTime,
        status: response.status,
      }
    }

    return {
      success: true,
      payload,
      requestId,
      responseTime,
      status: response.status,
    }
  } catch {
    const responseTime = Math.max(1, Math.round(performance.now() - startedAt))
    return {
      success: false,
      failureKind: init.signal?.aborted ? 'timeout' : 'network',
      responseTime,
    }
  }
}

function parseApiKeyModel(value: unknown): ApiKeyModel | null {
  if (typeof value === 'string') {
    const id = value.trim()
    if (!id) return null
    return { id, supportedEndpointTypes: ['openai'] }
  }

  const record = asRecord(value)
  if (!record || typeof record.id !== 'string' || !record.id.trim()) {
    return null
  }

  const rawEndpointTypes = record.supported_endpoint_types
  const supportedEndpointTypes = Array.isArray(rawEndpointTypes)
    ? rawEndpointTypes.filter(
        (endpoint): endpoint is ApiKeyModelEndpoint =>
          typeof endpoint === 'string' &&
          API_KEY_MODEL_ENDPOINT_SET.has(endpoint)
      )
    : (['openai'] as ApiKeyModelEndpoint[])

  return {
    id: record.id.trim(),
    ownedBy:
      typeof record.owned_by === 'string' && record.owned_by.trim()
        ? record.owned_by.trim()
        : undefined,
    supportedEndpointTypes: [...new Set(supportedEndpointTypes)],
  }
}

function normalizePreview(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined

  const normalized = value.replaceAll(/\s+/g, ' ').trim()
  if (!normalized) return undefined
  if (normalized.length <= RESPONSE_PREVIEW_MAX_LENGTH) return normalized
  return `${normalized.slice(0, RESPONSE_PREVIEW_MAX_LENGTH).trimEnd()}...`
}

function readModelText(content: unknown): string {
  if (typeof content === 'string') return content
  if (!Array.isArray(content)) return ''
  return content
    .map((item) => {
      const part = asRecord(item)
      return typeof part?.text === 'string' && part.thought !== true
        ? part.text
        : ''
    })
    .join('')
}

function getModelOutput(payload: unknown, endpoint: ApiKeyTestEndpoint) {
  const record = asRecord(payload)
  let text = ''
  let finishReason: unknown
  switch (endpoint) {
    case 'openai': {
      const choice = Array.isArray(record?.choices)
        ? asRecord(record.choices[0])
        : null
      text =
        readModelText(asRecord(choice?.message)?.content) ||
        readModelText(choice?.text)
      finishReason = choice?.finish_reason
      break
    }
    case 'openai-response':
    case 'openai-response-compact':
      text = readModelText(record?.output_text)
      if (!text && Array.isArray(record?.output)) {
        text = record.output
          .map((item) => readModelText(asRecord(item)?.content))
          .join('')
      }
      finishReason = record?.status
      break
    case 'anthropic':
      text = readModelText(record?.content)
      finishReason = record?.stop_reason
      break
    case 'gemini': {
      const candidate = Array.isArray(record?.candidates)
        ? asRecord(record.candidates[0])
        : null
      text = readModelText(asRecord(candidate?.content)?.parts)
      finishReason = candidate?.finishReason
      break
    }
  }
  return {
    text,
    finishReason: typeof finishReason === 'string' ? finishReason : '',
  }
}

function hasNonEmptyObjectArray(value: unknown): boolean {
  return Array.isArray(value) && value.some((item) => asRecord(item) !== null)
}

function hasTextContent(value: unknown): boolean {
  if (normalizePreview(value)) return true
  if (!Array.isArray(value)) return false

  return value.some((item) => normalizePreview(asRecord(item)?.text) != null)
}

function isValidApiKeyTestResponse(
  endpointType: ApiKeyTestEndpoint,
  payload: unknown
): boolean {
  const record = asRecord(payload)
  if (!record) return false

  switch (endpointType) {
    case 'openai':
      return (
        Array.isArray(record.choices) &&
        record.choices.some((choice) => {
          const choiceRecord = asRecord(choice)
          if (!choiceRecord) return false

          const message = asRecord(choiceRecord.message)
          return (
            hasTextContent(message?.content) ||
            normalizePreview(choiceRecord.text) != null
          )
        })
      )
    case 'openai-response':
    case 'openai-response-compact':
      return (
        normalizePreview(record.output_text) != null ||
        hasNonEmptyObjectArray(record.output)
      )
    case 'anthropic':
      return hasNonEmptyObjectArray(record.content)
    case 'gemini':
      return hasNonEmptyObjectArray(record.candidates)
    case 'jina-rerank':
      return hasNonEmptyObjectArray(record.results)
    case 'image-generation':
    case 'embeddings':
      return hasNonEmptyObjectArray(record.data)
  }
}

function buildApiKeyTestRequest(
  apiBaseUrl: string,
  model: string,
  endpointType: ApiKeyTestEndpoint,
  stream: boolean,
  scenario: ApiKeyTestScenario
): ApiKeyTestRequest {
  const normalizedBaseUrl = apiBaseUrl.trim().replace(/\/+$/, '')
  if (!supportsApiKeyTestMode(endpointType, scenario.mode)) {
    throw new Error('Unsupported test mode for endpoint')
  }
  let prompt = 'Reply with OK.'
  let instructions: string | undefined
  if (scenario.mode === 'pelican') {
    prompt =
      'Create an HTML file with an SVG 2D animation of a pelican riding a bicycle'
    instructions =
      'Return only one self-contained HTML document with an inline SVG containing visible shapes and CSS or SVG animation. Do not add comments, libraries, external assets, network requests, Markdown fences, or explanations.'
  } else if (scenario.mode === 'fingerprint') {
    prompt = scenario.prompt
  }
  const availability = scenario.mode === 'availability'
  const messages = [{ role: 'user', content: prompt }]

  switch (endpointType) {
    case 'openai': {
      const body: Record<string, unknown> = {
        model,
        messages: instructions
          ? [{ role: 'system', content: instructions }, ...messages]
          : messages,
        stream,
      }
      if (availability) {
        if (/^(o1|o3|o4)/.test(model)) {
          body.max_completion_tokens = 16
        } else if (model.includes('gemini')) {
          body.max_tokens = 3000
        } else if (model.includes('thinking') && !model.includes('claude')) {
          body.max_tokens = 50
        } else {
          body.max_tokens = 16
        }
      }
      return {
        body,
        endpointPath: '/v1/chat/completions',
        url: new URL(`${normalizedBaseUrl}/chat/completions`),
      }
    }
    case 'openai-response':
      return {
        body: {
          model,
          input: messages,
          instructions,
          max_output_tokens: availability ? 16 : undefined,
          stream,
        },
        endpointPath: '/v1/responses',
        url: new URL(`${normalizedBaseUrl}/responses`),
      }
    case 'openai-response-compact':
      return {
        body: { model, input: [{ role: 'user', content: prompt }] },
        endpointPath: '/v1/responses/compact',
        url: new URL(`${normalizedBaseUrl}/responses/compact`),
      }
    case 'anthropic': {
      const body: Record<string, unknown> = {
        model,
        max_tokens: availability ? 16 : 4096,
        messages,
        system: instructions,
      }
      if (stream) body.stream = true
      return {
        body,
        endpointPath: '/v1/messages',
        headers: { 'anthropic-version': '2023-06-01' },
        url: new URL(`${normalizedBaseUrl}/messages`),
      }
    }
    case 'gemini': {
      const url = new URL(normalizedBaseUrl)
      const rootPath = url.pathname.replace(/\/v1\/?$/, '').replace(/\/+$/, '')
      const action = stream ? 'streamGenerateContent' : 'generateContent'
      url.pathname = `${rootPath}/v1beta/models/${encodeURIComponent(model)}:${action}`
      if (stream) url.searchParams.set('alt', 'sse')
      return {
        body: {
          contents: [{ role: 'user', parts: [{ text: prompt }] }],
          systemInstruction: instructions
            ? { parts: [{ text: instructions }] }
            : undefined,
          generationConfig: availability
            ? { maxOutputTokens: 3000 }
            : undefined,
        },
        endpointPath: `/v1beta/models/${model}:${action}${stream ? '?alt=sse' : ''}`,
        url,
      }
    }
    case 'jina-rerank':
      return {
        body: {
          model,
          query: 'What is deep learning?',
          documents: [
            'Deep learning is a subset of machine learning.',
            'Machine learning is a field of artificial intelligence.',
          ],
          top_n: 1,
        },
        endpointPath: '/v1/rerank',
        url: new URL(`${normalizedBaseUrl}/rerank`),
      }
    case 'image-generation':
      return {
        body: {
          model,
          prompt: 'A solid black square.',
          n: 1,
          size: '1024x1024',
        },
        endpointPath: '/v1/images/generations',
        url: new URL(`${normalizedBaseUrl}/images/generations`),
      }
    case 'embeddings':
      return {
        body: { model, input: ['hello world'] },
        endpointPath: '/v1/embeddings',
        url: new URL(`${normalizedBaseUrl}/embeddings`),
      }
  }
}

function quoteCmdArgument(value: string): string {
  // Quote for curl.exe's argv first, then protect that command line from CMD.
  const argument = value
    .replaceAll(/(\\*)"/g, '$1$1\\"')
    .replace(/\\+$/, '$&$&')
  const quoted = `"${argument}"`
  if (!/["^&|<>()%!]/.test(value)) return quoted
  return quoted
    .replaceAll(/["^&|<>()%!]/g, '^$&')
    .replaceAll(/%(?=[a-zA-Z0-9_])/g, '%^')
}

function getApiKeyTestAuthHeader(
  endpointType: ApiKeyTestEndpoint,
  apiKey: string
): [string, string] {
  switch (endpointType) {
    case 'anthropic':
      return ['x-api-key', apiKey]
    case 'gemini':
      return ['x-goog-api-key', apiKey]
    default:
      return ['Authorization', `Bearer ${apiKey}`]
  }
}

/**
 * Build a ready-to-run streaming curl command without changing the browser
 * availability check, which intentionally uses a non-streaming response.
 */
export function buildApiKeyTestCurlCommand(
  apiBaseUrl: string,
  apiKey: string,
  model: string,
  endpointType: ApiKeyTestEndpoint,
  shell: ApiKeyTestShell = 'posix',
  scenario: ApiKeyTestScenario = { mode: 'availability' }
): string | null {
  if (
    !STREAMABLE_API_KEY_TEST_ENDPOINTS.has(endpointType) ||
    !apiBaseUrl.trim() ||
    !apiKey.trim() ||
    !model.trim()
  ) {
    return null
  }

  let request: ApiKeyTestRequest
  try {
    request = buildApiKeyTestRequest(
      apiBaseUrl,
      model,
      endpointType,
      true,
      scenario
    )
  } catch {
    return null
  }

  try {
    const [authHeaderName, authHeaderValue] = getApiKeyTestAuthHeader(
      endpointType,
      apiKey
    )
    const headers = new Headers({
      Accept: 'text/event-stream',
      [authHeaderName]: authHeaderValue,
      'Content-Type': 'application/json',
    })
    for (const [name, value] of Object.entries(request.headers ?? {})) {
      headers.set(name, value)
    }

    const url = request.url.toString()
    const headerLines = [
      `Accept: ${headers.get('Accept')}`,
      `${authHeaderName}: ${headers.get(authHeaderName)}`,
      `Content-Type: ${headers.get('Content-Type')}`,
      ...Object.entries(request.headers ?? {}).map(
        ([name, value]) => `${name}: ${value}`
      ),
    ]
    const body = JSON.stringify(request.body)
    if (shell === 'powershell') {
      // Feeding curl a config avoids native argument quoting differences
      // between Windows PowerShell 5.1 and PowerShell 7.
      const config = [
        `url = ${JSON.stringify(url)}`,
        ...headerLines.map((header) => `header = ${JSON.stringify(header)}`),
        `data = ${JSON.stringify(body)}`,
      ].join('\n')
      return `& {\n  $OutputEncoding = [System.Text.UTF8Encoding]::new($false)\n@'\n${config}\n'@ | curl.exe -N --config -\n}`
    }

    const quote =
      shell === 'cmd'
        ? quoteCmdArgument
        : (value: string) => `'${value.replaceAll("'", "'\\''")}'`
    const commandParts = [
      shell === 'cmd' ? 'curl.exe -N' : 'curl -N',
      quote(url),
      ...headerLines.map((header) => `-H ${quote(header)}`),
      `-d ${quote(body)}`,
    ]
    return commandParts.join(shell === 'cmd' ? ' ' : ' \\\n  ')
  } catch {
    return null
  }
}

// ============================================================================
// API Key Management
// ============================================================================

// Get paginated API keys list
export async function getApiKeys(
  params: GetApiKeysParams = {}
): Promise<GetApiKeysResponse> {
  const { p = 1, size = 10 } = params
  // Token lists are scoped to the authenticated dashboard user. They must
  // never share the global in-flight GET deduplication entry.
  const res = await api.get(`/api/token/?p=${p}&size=${size}`, {
    disableDuplicate: true,
    skipErrorHandler: true,
  })
  return normalizeApiKeysResponse(res.data)
}

// Search API keys with a unified query or legacy field-specific filters.
export async function searchApiKeys(
  params: SearchApiKeysParams
): Promise<GetApiKeysResponse> {
  const { query = '', keyword = '', token = '', p, size } = params
  const queryParams = new URLSearchParams()
  if (query) queryParams.set('query', query)
  if (keyword) queryParams.set('keyword', keyword)
  if (token) queryParams.set('token', token)
  if (p != null) queryParams.set('p', String(p))
  if (size != null) queryParams.set('size', String(size))
  const res = await api.get(`/api/token/search?${queryParams.toString()}`, {
    disableDuplicate: true,
  })
  return normalizeApiKeysResponse(res.data)
}

// Get single API key by ID
export async function getApiKey(id: number): Promise<ApiResponse<ApiKey>> {
  const res = await api.get(`/api/token/${id}`)
  return normalizeApiKeyResponse(res.data)
}

// Create a new API key
export async function createApiKey(
  data: ApiKeyFormData
): Promise<ApiResponse<ApiKey>> {
  const res = await api.post('/api/token/', data)
  return normalizeApiKeyResponse(res.data)
}

// Update an existing API key
export async function updateApiKey(
  data: ApiKeyFormData & { id: number }
): Promise<ApiResponse<ApiKey>> {
  const res = await api.put('/api/token/', data)
  return normalizeApiKeyResponse(res.data)
}

// Delete a single API key
export async function deleteApiKey(id: number): Promise<ApiResponse> {
  const res = await api.delete(`/api/token/${id}/`)
  return res.data
}

// Batch delete multiple API keys
export async function batchDeleteApiKeys(
  ids: number[]
): Promise<ApiResponse<number>> {
  const res = await api.post('/api/token/batch', { ids })
  return res.data
}

// Update API key status (enable/disable)
export async function updateApiKeyStatus(
  id: number,
  status: number
): Promise<ApiResponse<ApiKey>> {
  const res = await api.put('/api/token/?status_only=true', { id, status })
  return normalizeApiKeyResponse(res.data)
}

// Fetch the real (unmasked) key for a token by ID
export async function fetchTokenKey(
  id: number
): Promise<{ success: boolean; message?: string; data?: { key: string } }> {
  const res = await api.post(`/api/token/${id}/key`)
  return res.data
}

const ccSwitchUsageAuthorizationResponse = z.object({
  success: z.literal(true),
  data: z.object({
    access_token: z.string().min(1),
    user_id: z.number().int().positive(),
  }),
})

export async function authorizeCCSwitchUsage(
  id: number,
  signal: AbortSignal
): Promise<CCSwitchUsageAuthorization> {
  const res = await api.post<unknown>(
    `/api/token/${id}/usage-authorization`,
    undefined,
    {
      signal,
      timeout: 15_000,
      skipBusinessError: true,
      skipErrorHandler: true,
    }
  )
  const response = ccSwitchUsageAuthorizationResponse.safeParse(res.data)
  if (!response.success) {
    throw new Error('Invalid account usage authorization response')
  }
  return response.data.data
}

// Batch fetch real (unmasked) keys for multiple tokens
export async function fetchTokenKeysBatch(ids: number[]): Promise<{
  success: boolean
  message?: string
  data?: { keys: Record<number, string> }
}> {
  const res = await api.post('/api/token/batch/keys', { ids })
  return res.data
}

// Use credential-free public relay requests so API-key failures do not pass
// through the dashboard client's authentication interceptor.
export async function fetchApiKeyModels(
  apiBaseUrl: string,
  apiKey: string
): Promise<ApiKeyModelsResult> {
  const normalizedBaseUrl = apiBaseUrl.trim().replace(/\/+$/, '')
  if (!normalizedBaseUrl) {
    return { success: false, failureKind: 'invalid-response' }
  }

  const controller = new AbortController()
  const timeoutId = globalThis.setTimeout(
    () => controller.abort(),
    MODEL_LIST_TIMEOUT_MS
  )
  try {
    const modelsUrl = new URL(`${normalizedBaseUrl}/models`)
    const result = await requestApiKeyEndpoint(modelsUrl, {
      method: 'GET',
      signal: controller.signal,
      headers: {
        Accept: 'application/json',
        Authorization: `Bearer ${apiKey}`,
      },
    })
    if (!result.success) return result

    const payload = asRecord(result.payload)
    if (payload?.object !== 'list' || !Array.isArray(payload.data)) {
      return {
        success: false,
        failureKind: 'invalid-response',
        requestId: result.requestId,
        responseTime: result.responseTime,
      }
    }

    const modelsById = new Map<string, ApiKeyModel>()
    for (const value of payload.data) {
      const model = parseApiKeyModel(value)
      if (model && !modelsById.has(model.id)) {
        modelsById.set(model.id, model)
      }
    }

    return { success: true, models: [...modelsById.values()] }
  } catch {
    return { success: false, failureKind: 'invalid-response' }
  } finally {
    globalThis.clearTimeout(timeoutId)
  }
}

const fingerprintChallengeSchema = z.object({
  prompt: z.string().min(1),
  expected_count: z.number().int().positive(),
})
const diagnosticRequestConfig = {
  skipBusinessError: true,
  skipErrorHandler: true,
}

export async function fetchApiKeyFingerprintChallenge(): Promise<
  z.infer<typeof fingerprintChallengeSchema>
> {
  const { data } = await api.get<ApiResponse>(
    '/api/token/tests/fingerprint/challenge',
    diagnosticRequestConfig
  )
  if (!data.success) throw new Error(data.message)
  return fingerprintChallengeSchema.parse(data.data)
}

export async function testApiKeyModel(
  apiBaseUrl: string,
  apiKey: string,
  model: string,
  endpointType: ApiKeyTestEndpoint,
  scenario: ApiKeyTestScenario = { mode: 'availability' },
  signal?: AbortSignal
): Promise<ApiKeyModelTestResult> {
  let request: ApiKeyTestRequest
  try {
    request = buildApiKeyTestRequest(
      apiBaseUrl,
      model,
      endpointType,
      false,
      scenario
    )
  } catch {
    return {
      success: false,
      failureKind: 'invalid-response',
      endpointPath: '',
      endpointType,
    }
  }

  const headers = new Headers({
    Accept: 'application/json',
    Authorization: `Bearer ${apiKey}`,
    'Content-Type': 'application/json',
  })
  for (const [name, value] of Object.entries(request.headers ?? {})) {
    headers.set(name, value)
  }

  const result = await requestApiKeyEndpoint(request.url, {
    method: 'POST',
    signal,
    headers,
    body: JSON.stringify(request.body),
  })
  signal?.throwIfAborted()
  if (!result.success) {
    return {
      ...result,
      endpointPath: request.endpointPath,
      endpointType,
    }
  }

  const output = getModelOutput(result.payload, endpointType)
  const metadata = {
    endpointPath: request.endpointPath,
    endpointType,
    requestId: result.requestId,
    responseTime: result.responseTime,
  }
  if (
    !isValidApiKeyTestResponse(endpointType, result.payload) ||
    (scenario.mode !== 'availability' && !output.text.trim())
  ) {
    return {
      success: false,
      failureKind: 'invalid-response',
      ...metadata,
      status: result.status,
    }
  }

  if (scenario.mode === 'availability') {
    return {
      success: true,
      ...metadata,
      preview: normalizePreview(output.text),
    }
  }

  try {
    if (scenario.mode === 'fingerprint') {
      const { data } = await api.post<ApiResponse<ApiKeyFingerprintResult>>(
        '/api/token/tests/fingerprint/analyze',
        { text: output.text, expected_count: scenario.expected_count },
        { ...diagnosticRequestConfig, signal }
      )
      if (data.success && data.data) {
        return { success: true, ...metadata, fingerprint: data.data }
      }
      return {
        success: false,
        ...metadata,
        failureKind: 'api',
        message: data.message,
      }
    }
    const { data } = await api.post<ApiResponse<{ html: string }>>(
      '/api/token/tests/pelican/validate',
      { text: output.text, finish_reason: output.finishReason },
      { ...diagnosticRequestConfig, signal }
    )
    if (data.success && data.data?.html) {
      return { success: true, ...metadata, pelicanHtml: data.data.html }
    }
    return {
      success: false,
      ...metadata,
      failureKind: 'invalid-response',
      message: data.message,
    }
  } catch (error) {
    signal?.throwIfAborted()
    return {
      success: false,
      ...metadata,
      failureKind: 'api',
      message: error instanceof Error ? error.message : undefined,
    }
  }
}
