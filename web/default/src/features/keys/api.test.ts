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
import { afterEach, describe, test } from 'node:test'

import { api } from '@/lib/api'

import {
  buildApiKeyTestCurlCommand,
  fetchApiKeyFingerprintChallenge,
  fetchApiKeyModels,
  getApiKeys,
  getApiKeyTestModels,
  testApiKeyModel,
  type ApiKeyModel,
  type ApiKeyTestEndpoint,
} from './api'

const originalFetch = globalThis.fetch
const originalApiGet = api.get
const originalApiPost = api.post

afterEach(() => {
  globalThis.fetch = originalFetch
  api.get = originalApiGet
  api.post = originalApiPost
})

describe('API key management', () => {
  test('does not deduplicate user-scoped key lists across accounts', async () => {
    let requestConfig: { disableDuplicate?: boolean } | undefined
    api.get = (async (_url, config) => {
      requestConfig = config
      return {
        data: {
          success: true,
          data: { items: [], total: 0, page: 1, page_size: 100 },
        },
      }
    }) as typeof api.get

    await getApiKeys({ p: 1, size: 100 })
    assert.equal(requestConfig?.disableDuplicate, true)
  })

  test('normalizes legacy list responses without routing fields', async () => {
    const legacyKey = {
      id: 1,
      name: 'Legacy key',
      key: 'sk-legacy',
      status: 1,
      remain_quota: 100,
      used_quota: 0,
      unlimited_quota: false,
      expired_time: -1,
      created_time: 1,
      accessed_time: 0,
      group: 'default',
      model_limits_enabled: false,
      model_limits: '',
      allow_ips: '',
    }

    api.get = (async () => ({
      data: {
        success: true,
        data: {
          items: [legacyKey],
          total: 1,
          page: 1,
          page_size: 10,
        },
      },
    })) as typeof api.get

    const result = await getApiKeys()
    const apiKey = result.data?.items[0]

    assert.ok(apiKey)
    assert.deepEqual(apiKey.group_candidates, [])
    assert.equal(apiKey.group, 'default')
    assert.equal(apiKey.cross_group_retry, false)
    assert.equal(apiKey.daily_tokens, 0)
    assert.equal(apiKey.total_tokens, 0)
    assert.equal(apiKey.daily_quota, 0)
    assert.equal(apiKey.total_quota, 0)
    assert.equal(apiKey.current_concurrency, 0)
    assert.equal(apiKey.concurrency_degraded, false)
  })

  test('preserves API key usage metrics from list responses', async () => {
    api.get = (async () => ({
      data: {
        success: true,
        data: {
          items: [
            {
              id: 2,
              name: 'Metered key',
              key: 'sk-metered',
              status: 1,
              remain_quota: 100,
              used_quota: 200,
              daily_tokens: 34_670_000,
              total_tokens: 2_110_000_000,
              daily_quota: 3_000_000,
              total_quota: 76_000_000,
              current_concurrency: 2,
              concurrency_degraded: false,
              unlimited_quota: false,
              expired_time: -1,
              created_time: 1,
              accessed_time: 1,
              group: 'default',
              group_candidates: ['default'],
              cross_group_retry: false,
              model_limits_enabled: false,
              model_limits: '',
              allow_ips: '',
            },
          ],
          total: 1,
          page: 1,
          page_size: 10,
        },
      },
    })) as typeof api.get

    const result = await getApiKeys()
    const apiKey = result.data?.items[0]

    assert.ok(apiKey)
    assert.equal(apiKey.daily_tokens, 34_670_000)
    assert.equal(apiKey.total_tokens, 2_110_000_000)
    assert.equal(apiKey.daily_quota, 3_000_000)
    assert.equal(apiKey.total_quota, 76_000_000)
    assert.equal(apiKey.current_concurrency, 2)
    assert.equal(apiKey.concurrency_degraded, false)
  })
})

describe('API key availability test', () => {
  test('ranks only testable models available to the key and orders unranked models by name', () => {
    const models: ApiKeyModel[] = [
      { id: 'bravo', supportedEndpointTypes: ['openai'] },
      { id: 'video-only', supportedEndpointTypes: ['openai-video'] },
      { id: 'zulu', supportedEndpointTypes: ['anthropic'] },
      { id: 'alpha', supportedEndpointTypes: ['openai'] },
      { id: 'delta', supportedEndpointTypes: ['embeddings'] },
    ]
    const order = ['unavailable', 'video-only', 'zulu', 'delta']
    assert.deepEqual(
      getApiKeyTestModels(models, order).map((model) => model.id),
      ['zulu', 'delta', 'alpha', 'bravo']
    )
    assert.deepEqual(
      getApiKeyTestModels(models, []).map((model) => model.id),
      ['alpha', 'bravo', 'delta', 'zulu']
    )
  })

  test('loads and normalizes the models visible to the API key', async () => {
    let requestedUrl = ''
    let requestedInit: RequestInit | undefined
    globalThis.fetch = (async (input, init) => {
      requestedUrl = String(input)
      requestedInit = init
      return new Response(
        JSON.stringify({
          success: true,
          object: 'list',
          data: [
            {
              id: 'claude-sonnet-4-5',
              owned_by: 'anthropic',
              supported_endpoint_types: ['anthropic', 'openai', 'openai-video'],
            },
            'legacy-model',
            { id: 'claude-sonnet-4-5' },
          ],
        }),
        { status: 200 }
      )
    }) as typeof fetch

    const result = await fetchApiKeyModels(
      'https://api.example.com/v1/',
      'sk-secret'
    )

    assert.deepEqual(result, {
      success: true,
      models: [
        {
          id: 'claude-sonnet-4-5',
          ownedBy: 'anthropic',
          supportedEndpointTypes: ['anthropic', 'openai', 'openai-video'],
        },
        {
          id: 'legacy-model',
          supportedEndpointTypes: ['openai'],
        },
      ],
    })
    assert.equal(requestedUrl, 'https://api.example.com/v1/models')
    assert.equal(requestedUrl.includes('sk-secret'), false)
    assert.equal(requestedInit?.method, 'GET')
    assert.equal(requestedInit?.body, undefined)
    assert.equal(requestedInit?.credentials, 'omit')
    assert.equal(requestedInit?.cache, 'no-store')
    assert.equal(requestedInit?.redirect, 'error')
    assert.equal(
      new Headers(requestedInit?.headers).get('Authorization'),
      'Bearer sk-secret'
    )
  })

  test('returns the API error message for a rejected key', async () => {
    globalThis.fetch = (async () =>
      new Response(
        JSON.stringify({ error: { message: 'The API key is invalid.' } }),
        { status: 401 }
      )) as typeof fetch

    const result = await fetchApiKeyModels(
      'https://api.example.com/v1',
      'sk-invalid'
    )

    assert.equal(result.success, false)
    if (result.success) return
    assert.equal(result.failureKind, 'api')
    assert.equal(result.message, 'The API key is invalid.')
    assert.equal(result.status, 401)
  })

  test('rejects business errors and unexpected model responses', async () => {
    for (const response of [
      new Response(
        JSON.stringify({ success: false, message: 'Group lookup failed.' }),
        { status: 200 }
      ),
      new Response('<html>not an API response</html>', { status: 200 }),
    ]) {
      globalThis.fetch = (async () => response) as typeof fetch
      const result = await fetchApiKeyModels(
        'https://api.example.com/v1',
        'sk-secret'
      )
      assert.equal(result.success, false)
    }
  })

  test('builds the correct minimal request for every supported endpoint', async () => {
    const cases: Array<{
      endpointType: ApiKeyTestEndpoint
      expectedPath: string
      model: string
      responsePayload: unknown
      verifyBody: (body: Record<string, unknown>) => void
      verifyHeaders?: (headers: Headers) => void
    }> = [
      {
        endpointType: 'openai',
        expectedPath: '/v1/chat/completions',
        model: 'gpt-4o-mini',
        responsePayload: {
          choices: [{ message: { content: 'OK' } }],
        },
        verifyBody: (body) => {
          assert.equal(body.model, 'gpt-4o-mini')
          assert.equal(body.max_tokens, 16)
          assert.equal(body.stream, false)
          assert.ok(Array.isArray(body.messages))
        },
      },
      {
        endpointType: 'openai-response',
        expectedPath: '/v1/responses',
        model: 'gpt-5.1',
        responsePayload: { output_text: 'OK' },
        verifyBody: (body) => {
          assert.equal(body.model, 'gpt-5.1')
          assert.equal(body.max_output_tokens, 16)
          assert.equal(body.stream, false)
          assert.ok(Array.isArray(body.input))
        },
      },
      {
        endpointType: 'openai-response-compact',
        expectedPath: '/v1/responses/compact',
        model: 'gpt-5.1-compact',
        responsePayload: {
          output: [
            {
              type: 'message',
              content: [{ type: 'output_text', text: 'OK' }],
            },
          ],
        },
        verifyBody: (body) => {
          assert.equal(body.model, 'gpt-5.1-compact')
          assert.ok(Array.isArray(body.input))
        },
      },
      {
        endpointType: 'anthropic',
        expectedPath: '/v1/messages',
        model: 'claude-sonnet-4-5',
        responsePayload: {
          type: 'message',
          content: [{ type: 'text', text: 'OK' }],
        },
        verifyBody: (body) => {
          assert.equal(body.model, 'claude-sonnet-4-5')
          assert.equal(body.max_tokens, 16)
        },
        verifyHeaders: (headers) => {
          assert.equal(headers.get('anthropic-version'), '2023-06-01')
        },
      },
      {
        endpointType: 'gemini',
        expectedPath: '/v1beta/models/gemini-2.5-pro:generateContent',
        model: 'gemini-2.5-pro',
        responsePayload: {
          candidates: [{ content: { parts: [{ text: 'OK' }] } }],
        },
        verifyBody: (body) => {
          assert.ok(Array.isArray(body.contents))
          assert.deepEqual(body.generationConfig, { maxOutputTokens: 3000 })
        },
      },
      {
        endpointType: 'jina-rerank',
        expectedPath: '/v1/rerank',
        model: 'jina-reranker-v2-base-multilingual',
        responsePayload: {
          results: [{ index: 0, relevance_score: 0.99 }],
        },
        verifyBody: (body) => {
          assert.equal(body.top_n, 1)
          assert.ok(Array.isArray(body.documents))
        },
      },
      {
        endpointType: 'image-generation',
        expectedPath: '/v1/images/generations',
        model: 'dall-e-3',
        responsePayload: {
          data: [{ url: 'https://cdn.example.com/test.png' }],
        },
        verifyBody: (body) => {
          assert.equal(body.n, 1)
          assert.equal(body.size, '1024x1024')
        },
      },
      {
        endpointType: 'embeddings',
        expectedPath: '/v1/embeddings',
        model: 'text-embedding-3-small',
        responsePayload: {
          data: [{ index: 0, embedding: [0.1, 0.2] }],
        },
        verifyBody: (body) => {
          assert.ok(Array.isArray(body.input))
        },
      },
    ]

    for (const testCase of cases) {
      let requestedUrl = ''
      let requestedInit: RequestInit | undefined
      globalThis.fetch = (async (input, init) => {
        requestedUrl = String(input)
        requestedInit = init
        return new Response(JSON.stringify(testCase.responsePayload), {
          status: 200,
        })
      }) as typeof fetch

      const result = await testApiKeyModel(
        'https://api.example.com/v1',
        'sk-secret',
        testCase.model,
        testCase.endpointType
      )

      assert.equal(result.success, true)
      assert.equal(new URL(requestedUrl).pathname, testCase.expectedPath)
      assert.equal(requestedUrl.includes('sk-secret'), false)
      assert.equal(requestedInit?.method, 'POST')
      assert.equal(requestedInit?.credentials, 'omit')
      assert.equal(requestedInit?.cache, 'no-store')
      assert.equal(requestedInit?.redirect, 'error')

      const headers = new Headers(requestedInit?.headers)
      assert.equal(headers.get('Authorization'), 'Bearer sk-secret')
      assert.equal(headers.get('Content-Type'), 'application/json')
      testCase.verifyHeaders?.(headers)

      const body = JSON.parse(String(requestedInit?.body)) as Record<
        string,
        unknown
      >
      testCase.verifyBody(body)
    }
  })

  test('builds a shell-safe streaming curl command for streamable endpoints', () => {
    const openAiCommand = buildApiKeyTestCurlCommand(
      'https://api.example.com/v1/',
      'sk-test-key',
      'gpt-4o-mini',
      'openai'
    )

    assert.ok(openAiCommand)
    assert.match(openAiCommand, /^curl -N \\\n/)
    assert.match(
      openAiCommand,
      /https:\/\/api\.example\.com\/v1\/chat\/completions/
    )
    assert.match(openAiCommand, /"stream":true/)
    assert.match(openAiCommand, /Authorization: Bearer sk-test-key/)

    const responseCommand = buildApiKeyTestCurlCommand(
      'https://api.example.com/v1',
      "sk-o'neil",
      'gpt-5.1',
      'openai-response'
    )
    assert.ok(responseCommand)
    assert.match(responseCommand, /https:\/\/api\.example\.com\/v1\/responses/)
    assert.match(responseCommand, /"stream":true/)
    assert.match(responseCommand, /sk-o'\\''neil/)

    const anthropicCommand = buildApiKeyTestCurlCommand(
      'https://api.example.com/v1',
      'sk-anthropic',
      'claude-sonnet-4-5',
      'anthropic'
    )
    assert.ok(anthropicCommand)
    assert.match(anthropicCommand, /x-api-key: sk-anthropic/)
    assert.doesNotMatch(anthropicCommand, /Authorization:/)
    assert.match(anthropicCommand, /anthropic-version: 2023-06-01/)
    assert.match(anthropicCommand, /"stream":true/)

    const geminiCommand = buildApiKeyTestCurlCommand(
      'https://api.example.com/v1',
      'sk-gemini',
      'gemini-2.5-flash',
      'gemini'
    )
    assert.ok(geminiCommand)
    assert.match(
      geminiCommand,
      /v1beta\/models\/gemini-2\.5-flash:streamGenerateContent\?alt=sse/
    )
    assert.match(geminiCommand, /x-goog-api-key: sk-gemini/)
    assert.doesNotMatch(geminiCommand, /"stream":true/)
  })

  test('preserves the streaming request in a literal PowerShell curl config', () => {
    const model = `claude/测试 "A&B" $env:OS`
    const command = buildApiKeyTestCurlCommand(
      'https://api.example.com/v1',
      "sk-o'neil",
      model,
      'anthropic',
      'powershell'
    )
    assert.ok(command)
    const config = command.match(/@'\n([\s\S]+)\n'@ \| curl\.exe -N --config -/)
    assert.ok(config)
    const lines = config[1].split('\n')
    assert.ok(lines.includes('url = "https://api.example.com/v1/messages"'))
    assert.ok(lines.includes(`header = "x-api-key: sk-o'neil"`))
    assert.ok(lines.includes('header = "anthropic-version: 2023-06-01"'))
    const data = lines.find((line) => line.startsWith('data = '))
    assert.ok(data)
    const body = JSON.parse(JSON.parse(data.slice('data = '.length)))
    assert.equal(body.model, model)
    assert.equal(body.stream, true)
  })

  test('copies a single CMD command with quoted JSON and literal shell characters', () => {
    const command = buildApiKeyTestCurlCommand(
      'https://api.example.com/v1',
      'sk-test-key',
      'gpt-4o-mini',
      'openai',
      'cmd'
    )
    assert.ok(command)
    assert.match(
      command,
      /^curl\.exe -N "https:\/\/api\.example\.com\/v1\/chat\/completions"/
    )
    assert.ok(command.includes('-H "Authorization: Bearer sk-test-key"'))
    assert.ok(command.includes(String.raw`-d ^"{\^"model\^":\^"gpt-4o-mini\^"`))
    assert.ok(command.includes(String.raw`\^"stream\^":true`))
    assert.doesNotMatch(command, /[\r\n]/)

    const withSpecialChars = buildApiKeyTestCurlCommand(
      'https://api.example.com/v1',
      'sk-test-key',
      'model & %PATH%',
      'openai',
      'cmd'
    )
    assert.ok(withSpecialChars)
    assert.ok(withSpecialChars.includes('model ^& ^%^PATH^%'))
  })

  test('does not offer streaming curl commands for non-streaming endpoints', () => {
    assert.equal(
      buildApiKeyTestCurlCommand(
        'https://api.example.com/v1',
        'sk-test-key',
        'text-embedding-3-small',
        'embeddings'
      ),
      null
    )
    assert.equal(
      buildApiKeyTestCurlCommand('', 'sk-test-key', 'gpt-4o-mini', 'openai'),
      null
    )
    assert.equal(
      buildApiKeyTestCurlCommand(
        'https://api.example.com/v1',
        '   ',
        'gpt-4o-mini',
        'openai'
      ),
      null
    )
  })

  test('uses the returned fingerprint challenge in relay and terminal requests and scores the full reply', async () => {
    const challenge = {
      prompt: 'Generate a sequence of 300 integers.',
      expected_count: 300,
    }
    const reply = '1, 2, 3, '.repeat(100)
    const analysis = {
      prediction: 'Example',
      decision: 'scored',
      confidence: 0.72,
    }
    api.get = (async (url) => {
      assert.equal(url, '/api/token/tests/fingerprint/challenge')
      return { data: { success: true, data: challenge } }
    }) as typeof api.get
    const scenario = {
      mode: 'fingerprint' as const,
      ...(await fetchApiKeyFingerprintChallenge()),
    }
    const command = buildApiKeyTestCurlCommand(
      'https://api.example.com/v1',
      'sk-test',
      'gemini',
      'gemini',
      'cmd',
      scenario
    )
    assert.ok(command)
    assert.ok(command.includes(challenge.prompt))
    assert.doesNotMatch(command, /pelican|Reply with OK/)
    let requestedBody: Record<string, unknown> = {}
    globalThis.fetch = async (_input, init) => {
      requestedBody = JSON.parse(String(init?.body))
      return Response.json({
        candidates: [
          {
            content: {
              parts: [
                { thought: true, text: 'Reasoning' },
                { text: reply.slice(0, 300) },
                { text: reply.slice(300) },
              ],
            },
          },
        ],
      })
    }
    let analysisInput: unknown
    api.post = (async (url, data) => {
      assert.equal(url, '/api/token/tests/fingerprint/analyze')
      analysisInput = data
      return { data: { success: true, data: analysis } }
    }) as typeof api.post
    const result = await testApiKeyModel(
      'https://api.example.com/v1',
      'sk-test',
      'gemini',
      'gemini',
      scenario
    )
    assert.deepEqual(requestedBody.contents, [
      { role: 'user', parts: [{ text: challenge.prompt }] },
    ])
    assert.equal(requestedBody.systemInstruction, undefined)
    assert.deepEqual(analysisInput, { text: reply, expected_count: 300 })
    assert.ok(result.success)
    assert.deepEqual(result.fingerprint, analysis)
  })

  test('passes complete pelican output and its finish reason to the HTML validator', async () => {
    const html = '<html><body><svg><circle/><animate/></svg></body></html>'
    const scenario = { mode: 'pelican' } as const
    for (const endpoint of [
      'openai',
      'openai-response',
      'anthropic',
      'gemini',
    ] as const) {
      const command = buildApiKeyTestCurlCommand(
        'https://api.example.com/v1',
        'sk-test',
        'test',
        endpoint,
        'posix',
        scenario
      )
      assert.ok(command)
      assert.ok(command.includes('a pelican riding a bicycle'))
      assert.ok(
        command.includes('Return only one self-contained HTML document')
      )
      assert.doesNotMatch(command, /"max_(?:output_|completion_)?tokens":16\b/)
    }
    globalThis.fetch = async () =>
      Response.json({
        content: [{ type: 'text', text: html }],
        stop_reason: 'end_turn',
      })
    let validatorInput: unknown
    api.post = (async (url, input) => {
      assert.equal(url, '/api/token/tests/pelican/validate')
      validatorInput = input
      return { data: { success: true, data: { html } } }
    }) as typeof api.post
    const success = await testApiKeyModel(
      'https://api.example.com/v1',
      'sk-test',
      'claude',
      'anthropic',
      scenario
    )
    assert.deepEqual(validatorInput, { text: html, finish_reason: 'end_turn' })
    assert.ok(success.success)
    assert.equal(success.pelicanHtml, html)
    api.post = (async () => ({
      data: { success: false, message: 'Incomplete SVG' },
    })) as typeof api.post
    const failure = await testApiKeyModel(
      'https://api.example.com/v1',
      'sk-test',
      'claude',
      'anthropic',
      scenario
    )
    assert.equal(failure.success, false)
    if (!failure.success) assert.equal(failure.message, 'Incomplete SVG')
  })

  test('rejects diagnostic tests on non-text-generation endpoints before sending a relay request', async () => {
    let calls = 0
    globalThis.fetch = async () => {
      calls += 1
      return Response.json({})
    }
    const scenario = { mode: 'pelican' } as const
    for (const endpoint of [
      'embeddings',
      'image-generation',
      'jina-rerank',
      'openai-response-compact',
    ] as const) {
      const args = [
        'https://api.example.com/v1',
        'sk-test',
        'test',
        endpoint,
      ] as const
      assert.equal(buildApiKeyTestCurlCommand(...args, 'posix', scenario), null)
      assert.equal((await testApiKeyModel(...args, scenario)).success, false)
    }
    assert.equal(calls, 0)
  })

  test('returns response metadata and a compact text preview', async () => {
    globalThis.fetch = (async () =>
      new Response(
        JSON.stringify({
          choices: [{ message: { content: '  OK\n' } }],
        }),
        {
          status: 200,
          headers: {
            'X-Oneapi-Request-Id': 'req-oneapi-123',
            'x-request-id': 'req-fallback-123',
          },
        }
      )) as typeof fetch

    const result = await testApiKeyModel(
      'https://api.example.com/v1',
      'sk-secret',
      'gpt-4o-mini',
      'openai'
    )

    assert.equal(result.success, true)
    if (!result.success) return
    assert.equal(result.endpointPath, '/v1/chat/completions')
    assert.equal(result.endpointType, 'openai')
    assert.equal(result.preview, 'OK')
    assert.equal(result.requestId, 'req-oneapi-123')
    assert.ok(result.responseTime >= 1)
  })

  test('rejects malformed successful responses for every endpoint', async () => {
    const cases: Array<{
      endpointType: ApiKeyTestEndpoint
      model: string
      responsePayload: unknown
    }> = [
      {
        endpointType: 'openai',
        model: 'gpt-4o-mini',
        responsePayload: { choices: [] },
      },
      {
        endpointType: 'openai-response',
        model: 'gpt-5.1',
        responsePayload: { output: [] },
      },
      {
        endpointType: 'openai-response-compact',
        model: 'gpt-5.1-compact',
        responsePayload: { output: null },
      },
      {
        endpointType: 'anthropic',
        model: 'claude-sonnet-4-5',
        responsePayload: { content: [] },
      },
      {
        endpointType: 'gemini',
        model: 'gemini-2.5-pro',
        responsePayload: { candidates: [] },
      },
      {
        endpointType: 'jina-rerank',
        model: 'jina-reranker-v2-base-multilingual',
        responsePayload: { results: [] },
      },
      {
        endpointType: 'image-generation',
        model: 'dall-e-3',
        responsePayload: { data: [] },
      },
      {
        endpointType: 'embeddings',
        model: 'text-embedding-3-small',
        responsePayload: { data: [] },
      },
    ]

    for (const testCase of cases) {
      globalThis.fetch = (async () =>
        new Response(JSON.stringify(testCase.responsePayload), {
          status: 200,
          headers: { 'X-Oneapi-Request-Id': 'req-malformed-200' },
        })) as typeof fetch

      const result = await testApiKeyModel(
        'https://api.example.com/v1',
        'sk-secret',
        testCase.model,
        testCase.endpointType
      )

      assert.equal(result.success, false)
      if (result.success) continue
      assert.equal(result.failureKind, 'invalid-response')
      assert.equal(result.endpointType, testCase.endpointType)
      assert.equal(result.requestId, 'req-malformed-200')
      assert.equal(result.status, 200)
      assert.ok(result.responseTime != null && result.responseTime >= 1)
    }
  })

  test('preserves API errors and request identifiers from model tests', async () => {
    globalThis.fetch = (async () =>
      new Response(
        JSON.stringify({ error: { message: 'Model is unavailable.' } }),
        { status: 503, headers: { 'x-request-id': 'req-failed-456' } }
      )) as typeof fetch

    const result = await testApiKeyModel(
      'https://api.example.com/v1',
      'sk-secret',
      'gpt-4o-mini',
      'openai'
    )

    assert.equal(result.success, false)
    if (result.success) return
    assert.equal(result.failureKind, 'api')
    assert.equal(result.message, 'Model is unavailable.')
    assert.equal(result.requestId, 'req-failed-456')
    assert.equal(result.status, 503)
    assert.equal(result.endpointPath, '/v1/chat/completions')
  })
})
