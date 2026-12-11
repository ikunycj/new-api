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
import { create } from 'zustand'

import {
  testApiKeyModel,
  type ApiKeyModelTestResult,
  type ApiKeyTestEndpoint,
  type ApiKeyTestMode,
  type ApiKeyTestScenario,
} from '@/features/keys/api'
import { useAuthStore } from '@/stores/auth-store'

type TestSelection = {
  model: string
  endpoint: ApiKeyTestEndpoint
  mode: ApiKeyTestMode
}

type TestRecord = {
  apiBaseUrl: string
  keyId: number
  pending?: TestSelection & { controller: AbortController }
  completed?: TestSelection & { result: ApiKeyModelTestResult }
}

type TestState = {
  records: TestRecord[]
  start: (
    apiBaseUrl: string,
    keyId: number,
    tokenKey: string,
    model: string,
    endpoint: ApiKeyTestEndpoint,
    scenario: ApiKeyTestScenario
  ) => Promise<void>
  cancel: (record: TestRecord) => void
}

// Most recently started first, so the page-level dialog can resume the last key.
export const useApiKeyTestStore = create<TestState>((set, get) => ({
  records: [],
  start: async (apiBaseUrl, keyId, tokenKey, model, endpoint, scenario) => {
    const records = get().records
    const previous = records.find(
      (record) => record.apiBaseUrl === apiBaseUrl && record.keyId === keyId
    )
    if (previous?.pending) return

    const controller = new AbortController()
    const selection = { model, endpoint, mode: scenario.mode }
    const running: TestRecord = {
      apiBaseUrl,
      keyId,
      pending: { ...selection, controller },
      completed: previous?.completed,
    }
    set({
      records: [running, ...records.filter((record) => record !== previous)],
    })
    let result: ApiKeyModelTestResult
    try {
      result = await testApiKeyModel(
        apiBaseUrl,
        tokenKey,
        model,
        endpoint,
        scenario,
        controller.signal
      )
    } catch (error) {
      if (controller.signal.aborted) return
      result = {
        success: false,
        failureKind: 'invalid-response',
        endpointPath: '',
        endpointType: endpoint,
        message: error instanceof Error ? error.message : undefined,
      }
    }
    if (controller.signal.aborted) return
    set((state) => ({
      records: state.records.map((record) =>
        record === running
          ? { apiBaseUrl, keyId, completed: { ...selection, result } }
          : record
      ),
    }))
  },
  cancel: (record) => {
    if (!record.pending) return
    record.pending.controller.abort()
    set((state) => ({
      records: state.records.flatMap((entry) => {
        if (entry !== record) return [entry]
        return entry.completed
          ? [
              {
                apiBaseUrl: entry.apiBaseUrl,
                keyId: entry.keyId,
                completed: entry.completed,
              },
            ]
          : []
      }),
    }))
  },
}))

useAuthStore.subscribe((state, previous) => {
  if (state.auth.user?.id === previous.auth.user?.id) return
  for (const record of useApiKeyTestStore.getState().records) {
    record.pending?.controller.abort()
  }
  useApiKeyTestStore.setState({ records: [] })
})
