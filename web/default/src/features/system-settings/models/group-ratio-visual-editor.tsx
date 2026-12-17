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
import {
  Add01Icon,
  Delete02Icon,
  InformationCircleIcon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, useMemo, useCallback, useEffect, memo } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable } from '@/components/data-table/static/static-data-table'
import {
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  getChannelMonitors,
  getPricingGroupMetrics,
  runChannelMonitor,
  updateChannelMonitor,
} from '@/features/channel-monitors/api'
import {
  ChannelMonitorFormCard,
  ChannelMonitorSheet,
} from '@/features/channel-monitors/components/monitor-sheet'
import { PricingGroupMonitorControl } from '@/features/channel-monitors/components/pricing-group-monitor-control'
import type {
  ChannelMonitor,
  ChannelMonitorSettingsPayload,
  PricingGroupMetrics,
} from '@/features/channel-monitors/types'
import { CHANNEL_TYPE_OPTIONS } from '@/features/channels/constants'
import { CHANNEL_TYPE_ADVANCED_CUSTOM } from '@/features/channels/lib/advanced-custom'
import {
  getChannelTypeIcon,
  getChannelTypeLabel,
} from '@/features/channels/lib/channel-utils'
import { formatQuota } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'

import { safeJsonParse, tryJsonParse } from '../utils/json-parser'
import { PricingGroupModelAllowlistField } from './pricing-group-model-allowlist-field'
import {
  STRATEGY_WEIGHT_FIELDS,
  strategyWeightPercentages,
  validMultiplierBounds,
  type StrategyWeightDraft,
} from './routing-strategy-weights'

type GroupRatioVisualEditorProps = {
  groupRatio: string
  pricingGroupType: string
  pricingGroupLogoType: string
  pricingGroupEnabled: string
  pricingGroupDisplayName: string
  pricingGroupRemark: string
  pricingGroupModelAllowlist: string
  pricingGroupOrder: string
  pricingGroupRetryPolicy: string
  pricingGroupRoutingStrategy: string
  savedGroupRatio: string
  isSaving: boolean
  isSaveDisabled: boolean
  saveError?: string
  onSave: (onSaved: () => void) => void
  onChange: (field: string, value: string) => void
  onValidationChange: (isValid: boolean) => void
}

type GroupPricingRow = {
  _id: string
  // Existing group keys are the persisted identity used by channels, tokens,
  // abilities, and historical logs. New rows keep this empty until saved.
  identityName: string
  groupType: PricingGroupType
  logoType: number
  name: string
  displayName: string
  remark: string
  modelAllowlist: string[] | null
  enabled: boolean
  ratio: string
  retryMode: PricingGroupRetryMode
  retryTimes: string
  strategyId: string
}

type PricingGroupType = 'normal' | 'subscription'

const GROUP_TYPE_ITEMS = [
  { value: 'normal', label: '普通' },
  { value: 'subscription', label: '订阅专属' },
] as const

type PricingGroupRetryMode = 'fixed' | 'follow_channels'

type PricingGroupRetryPolicy = {
  mode: PricingGroupRetryMode
  retry_times: number
}

type PricingGroupRoutingStrategy = {
  name: string
  min_price_multiplier: number | null
  max_price_multiplier: number | null
  price_weight: number
  availability_weight: number
  load_weight: number
  ttft_weight: number
  recent_test_ttft_weight: number
  iq_test_confidence_weight: number
}

type PricingGroupRoutingConfiguration = {
  strategies: Record<string, PricingGroupRoutingStrategy>
  group_bindings: Record<string, string>
}

type StrategyDraft = StrategyWeightDraft & {
  minMultiplier: string
  maxMultiplier: string
  _id: string
  id: string
  name: string
}

type GroupPricingEditorState = {
  rows: GroupPricingRow[]
  strategies: StrategyDraft[]
}

const sectionCardClassName =
  'relative shadow-sm ring-0 before:pointer-events-none before:absolute before:inset-0 before:rounded-xl before:border before:border-border/90'
const sectionHeaderClassName = 'border-b bg-muted/20'
const EMPTY_CHANNEL_MONITORS: ChannelMonitor[] = []
const EMPTY_PRICING_GROUP_METRICS: PricingGroupMetrics[] = []
const DEFAULT_GROUP_RETRY_TIMES = 3
const MAX_GROUP_RETRY_TIMES = 100
const RETRY_MODE_ITEMS = [
  { value: 'fixed', label: '固定次数' },
  { value: 'follow_channels', label: '跟随渠道' },
] as const
const DEFAULT_ROUTING_STRATEGY_DEFINITIONS: Array<{
  id: string
  name: string
  weights: [number, number, number, number, number, number]
}> = [
  { id: 'price_first', name: '价格优先', weights: [65, 20, 15, 0, 0, 0] },
  { id: 'balanced', name: '均衡', weights: [40, 40, 20, 0, 0, 0] },
  { id: 'stable', name: '稳定', weights: [20, 60, 20, 0, 0, 0] },
]
let groupPricingIdCounter = 0
function createGroupPricingId() {
  groupPricingIdCounter += 1
  return `gpr_${groupPricingIdCounter}`
}

let strategyDraftIdCounter = 0
function createStrategyDraftId() {
  strategyDraftIdCounter += 1
  return `strategy_draft_${strategyDraftIdCounter}`
}

function normalizeRatio(value: unknown): number {
  const parsed = Number(value)
  return Number.isFinite(parsed) ? parsed : 1
}

function parseRatioMap(value: string): Record<string, number> {
  return safeJsonParse<Record<string, number>>(value, {
    fallback: {},
    silent: true,
  })
}

function parsePricingGroupEnabled(
  value: string,
  groupNames: string[]
): Record<string, boolean> {
  const parsed = safeJsonParse<Record<string, unknown>>(value, {
    fallback: {},
    silent: true,
  })
  return Object.fromEntries(
    groupNames.map((name) => [
      name,
      typeof parsed[name] === 'boolean' ? parsed[name] : true,
    ])
  )
}

function parseGroupStringMap(
  value: string,
  groupNames?: readonly string[]
): Record<string, string> {
  const parsed = safeJsonParse<Record<string, unknown>>(value, {
    fallback: {},
    silent: true,
  })
  const allowedNames = groupNames ? new Set(groupNames) : null
  const result: Record<string, string> = {}
  for (const [groupName, text] of Object.entries(parsed)) {
    if (allowedNames && !allowedNames.has(groupName)) continue
    if (typeof text === 'string') {
      result[groupName] = text
    }
  }
  return result
}

function parsePricingGroupDisplayName(
  value: string,
  groupNames?: readonly string[]
): Record<string, string> {
  const parsed = safeJsonParse<Record<string, unknown>>(value, {
    fallback: {},
    silent: true,
  })
  const allowedNames = groupNames ? new Set(groupNames) : null
  const result: Record<string, string> = {}
  for (const [groupName, displayName] of Object.entries(parsed)) {
    if (allowedNames && !allowedNames.has(groupName)) continue
    if (typeof displayName === 'string' && displayName.trim() !== '') {
      result[groupName] = displayName
    }
  }
  return result
}

function parsePricingGroupOrder(value: string): string[] {
  return safeJsonParse<string[]>(value, {
    fallback: [],
    silent: true,
  }).filter((name) => typeof name === 'string' && name.trim() !== '')
}

function parsePricingGroupModelAllowlist(value: string) {
  return (
    safeJsonParse<Record<string, string[]>>(value, {
      fallback: {},
      silent: true,
    }) ?? {}
  )
}

function parsePricingGroupRetryPolicy(
  value: string
): Record<string, PricingGroupRetryPolicy> {
  const parsed = safeJsonParse<
    Record<string, Partial<PricingGroupRetryPolicy>>
  >(value, {
    fallback: {},
    silent: true,
  })
  const result: Record<string, PricingGroupRetryPolicy> = {}
  for (const [group, policy] of Object.entries(parsed)) {
    const mode: PricingGroupRetryMode =
      policy.mode === 'fixed' ? 'fixed' : 'follow_channels'
    const retryTimes = Number(policy.retry_times)
    result[group] = {
      mode,
      retry_times:
        mode === 'fixed' && Number.isInteger(retryTimes)
          ? Math.min(MAX_GROUP_RETRY_TIMES, Math.max(0, retryTimes))
          : 0,
    }
  }
  return result
}

function asRecord(value: unknown): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    return {}
  }
  return value as Record<string, unknown>
}

function parsePricingGroupRoutingConfiguration(
  value: string,
  groupNames: string[] = []
): PricingGroupRoutingConfiguration {
  const trimmedValue = value.trim()
  const useDefaults =
    trimmedValue === '' || trimmedValue === '{}' || trimmedValue === 'null'
  const parsed = tryJsonParse<unknown>(value)
  const raw = useDefaults
    ? {
        strategies: Object.fromEntries(
          DEFAULT_ROUTING_STRATEGY_DEFINITIONS.map((definition) => [
            definition.id,
            {
              name: definition.name,
              price_weight: definition.weights[0],
              availability_weight: definition.weights[1],
              load_weight: definition.weights[2],
              ttft_weight: definition.weights[3],
              recent_test_ttft_weight: definition.weights[4],
              iq_test_confidence_weight: definition.weights[5],
            },
          ])
        ),
        group_bindings: Object.fromEntries(
          groupNames.map((groupName) => [groupName, 'balanced'])
        ),
      }
    : asRecord(parsed.success ? parsed.data : {})
  const rawStrategies = asRecord(raw.strategies)

  const strategies: Record<string, PricingGroupRoutingStrategy> = {}
  for (const [strategyId, rawDefinition] of Object.entries(rawStrategies)) {
    const definition = asRecord(rawDefinition)
    const name = typeof definition.name === 'string' ? definition.name : ''
    const readWeight = (key: string) => {
      const weight = definition[key]
      return typeof weight === 'number' ? weight : Number.NaN
    }
    strategies[strategyId] = {
      name,
      min_price_multiplier:
        typeof definition.min_price_multiplier === 'number'
          ? definition.min_price_multiplier
          : null,
      max_price_multiplier:
        typeof definition.max_price_multiplier === 'number'
          ? definition.max_price_multiplier
          : null,
      price_weight: readWeight('price_weight'),
      availability_weight: readWeight('availability_weight'),
      load_weight: readWeight('load_weight'),
      // Older saved configurations predate TTFT routing and omit this field.
      ttft_weight: readWeight('ttft_weight') || 0,
      // Older saved configurations predate recent-test TTFT routing.
      recent_test_ttft_weight: readWeight('recent_test_ttft_weight') || 0,
      // Older saved configurations predate IQ confidence routing.
      iq_test_confidence_weight: readWeight('iq_test_confidence_weight') || 0,
    }
  }

  const rawBindings = asRecord(raw.group_bindings)
  const groupBindings: Record<string, string> = {}
  for (const groupName of groupNames) {
    const configured = rawBindings[groupName]
    groupBindings[groupName] = typeof configured === 'string' ? configured : ''
  }

  return { strategies, group_bindings: groupBindings }
}

function strategyDraftsFromConfiguration(
  configuration: PricingGroupRoutingConfiguration
): StrategyDraft[] {
  return Object.entries(configuration.strategies).map(([id, strategy]) => ({
    _id: createStrategyDraftId(),
    id,
    name: strategy.name,
    minMultiplier: String(strategy.min_price_multiplier ?? ''),
    maxMultiplier: String(strategy.max_price_multiplier ?? ''),
    priceWeight: String(strategy.price_weight),
    availabilityWeight: String(strategy.availability_weight),
    loadWeight: String(strategy.load_weight),
    ttftWeight: String(strategy.ttft_weight),
    recentTestTTFTWeight: String(strategy.recent_test_ttft_weight),
    iqTestConfidenceWeight: String(strategy.iq_test_confidence_weight),
  }))
}

function normalizeRetryTimes(value: string): number {
  if (value.trim() === '') return DEFAULT_GROUP_RETRY_TIMES
  const parsed = Number(value)
  if (!Number.isFinite(parsed)) return DEFAULT_GROUP_RETRY_TIMES
  return Math.min(MAX_GROUP_RETRY_TIMES, Math.max(0, Math.trunc(parsed)))
}

function isValidFixedRetryTimes(value: string): boolean {
  if (value.trim() === '') return false
  const retryTimes = Number(value)
  return (
    Number.isInteger(retryTimes) &&
    retryTimes >= 0 &&
    retryTimes <= MAX_GROUP_RETRY_TIMES
  )
}

function isValidGroupRatio(value: string): boolean {
  if (value.trim() === '') return false
  const ratio = Number(value)
  return Number.isFinite(ratio) && ratio >= 0
}

function isValidStrategyDraft(strategy: StrategyDraft): boolean {
  return (
    strategy.id.trim() !== '' &&
    strategy.id.trim() === strategy.id &&
    strategy.name.trim() !== '' &&
    validMultiplierBounds(strategy.minMultiplier, strategy.maxMultiplier) &&
    strategyWeightPercentages(strategy) !== null
  )
}

function isValidGroupPricingRow(
  row: GroupPricingRow,
  strategyIds: ReadonlySet<string>
): boolean {
  if (!row.name.trim() || !isValidGroupRatio(row.ratio)) return false
  if (!strategyIds.has(row.strategyId)) return false
  if (row.modelAllowlist?.length === 0) return false
  if (
    row.retryMode !== 'follow_channels' &&
    !isValidFixedRetryTimes(row.retryTimes)
  ) {
    return false
  }
  return true
}

function groupPricingRowsAreValid(
  rows: GroupPricingRow[],
  strategies: StrategyDraft[]
): boolean {
  const names = new Set<string>()
  const strategyIds = new Set<string>()
  const strategyNames = new Set<string>()
  for (const strategy of strategies) {
    if (!isValidStrategyDraft(strategy)) return false
    if (strategyIds.has(strategy.id)) return false
    if (strategyNames.has(strategy.name.trim())) return false
    strategyIds.add(strategy.id)
    strategyNames.add(strategy.name.trim())
  }
  if (strategies.length === 0) return false
  for (const row of rows) {
    if (!isValidGroupPricingRow(row, strategyIds)) return false
    const name = row.name.trim()
    if (names.has(name)) return false
    names.add(name)
  }
  return true
}

function getOrderedGroupNames(
  groupRatio: string,
  pricingGroupOrder: string
): string[] {
  const ratioMap = parseRatioMap(groupRatio)
  const configuredNames = Object.keys(ratioMap)
  const configuredOrder = parsePricingGroupOrder(pricingGroupOrder)
  return [
    ...configuredOrder.filter((name) => name in ratioMap),
    ...configuredNames.filter((name) => !configuredOrder.includes(name)),
  ]
}

function parseGroupLogoTypes(
  value: string,
  names: string[]
): Record<string, number> {
  const configured = safeJsonParse<Record<string, number>>(value, {
    fallback: {},
    silent: true,
  })
  return Object.fromEntries(
    names.map((name) => [
      name,
      configured[name] ?? CHANNEL_TYPE_ADVANCED_CUSTOM,
    ])
  )
}

function buildGroupPricingRows(
  groupRatio: string,
  pricingGroupType: string,
  pricingGroupLogoType: string,
  pricingGroupEnabled: string,
  pricingGroupDisplayName: string,
  pricingGroupRemark: string,
  pricingGroupModelAllowlist: string,
  pricingGroupOrder: string,
  pricingGroupRetryPolicy: string,
  configuration: PricingGroupRoutingConfiguration
): GroupPricingRow[] {
  const ratioMap = parseRatioMap(groupRatio)
  const orderedNames = getOrderedGroupNames(groupRatio, pricingGroupOrder)
  const types = safeJsonParse<Record<string, PricingGroupType>>(
    pricingGroupType,
    { fallback: {}, silent: true }
  )
  const logoTypes = parseGroupLogoTypes(pricingGroupLogoType, orderedNames)
  const enabledByName = parsePricingGroupEnabled(
    pricingGroupEnabled,
    orderedNames
  )
  const remarksByName = parseGroupStringMap(pricingGroupRemark, orderedNames)
  const displayNamesByName = parsePricingGroupDisplayName(
    pricingGroupDisplayName,
    orderedNames
  )
  const retryPolicies = parsePricingGroupRetryPolicy(pricingGroupRetryPolicy)
  const modelAllowlists = parsePricingGroupModelAllowlist(
    pricingGroupModelAllowlist
  )

  return orderedNames.map((name) => {
    const retryPolicy = retryPolicies[name] ?? {
      mode: 'follow_channels',
      retry_times: 0,
    }
    return {
      _id: createGroupPricingId(),
      identityName: name,
      groupType: types[name] ?? 'normal',
      logoType: logoTypes[name],
      name,
      displayName: displayNamesByName[name] ?? '',
      remark: remarksByName[name] ?? '',
      modelAllowlist: Object.hasOwn(modelAllowlists, name)
        ? modelAllowlists[name]
        : null,
      enabled: enabledByName[name],
      ratio: String(normalizeRatio(ratioMap[name])),
      retryMode: retryPolicy.mode,
      retryTimes: String(retryPolicy.retry_times),
      strategyId: configuration.group_bindings[name] ?? '',
    }
  })
}

function serializeGroupPricingState(
  rows: GroupPricingRow[],
  strategies: StrategyDraft[]
) {
  const groupRatio: Record<string, number> = {}
  const pricingGroupType: Record<string, PricingGroupType> = {}
  const pricingGroupLogoType: Record<string, number> = {}
  const pricingGroupEnabled: Record<string, boolean> = {}
  const pricingGroupDisplayName: Record<string, string> = {}
  const pricingGroupRemark: Record<string, string> = {}
  const pricingGroupModelAllowlist = new Map<string, string[]>()
  const pricingGroupOrder: string[] = []
  const pricingGroupRetryPolicy: Record<string, PricingGroupRetryPolicy> = {}
  const pricingGroupRoutingStrategies: Record<
    string,
    PricingGroupRoutingStrategy
  > = {}
  const groupBindings: Record<string, string> = {}

  for (const strategy of strategies) {
    pricingGroupRoutingStrategies[strategy.id] = {
      name: strategy.name,
      min_price_multiplier:
        strategy.minMultiplier === '' ? null : Number(strategy.minMultiplier),
      max_price_multiplier:
        strategy.maxMultiplier === '' ? null : Number(strategy.maxMultiplier),
      price_weight: Number(strategy.priceWeight),
      availability_weight: Number(strategy.availabilityWeight),
      load_weight: Number(strategy.loadWeight),
      ttft_weight: Number(strategy.ttftWeight),
      recent_test_ttft_weight: Number(strategy.recentTestTTFTWeight),
      iq_test_confidence_weight: Number(strategy.iqTestConfidenceWeight),
    }
  }

  for (const row of rows) {
    const name = (row.identityName.trim() || row.name).trim()
    if (!name) continue
    if (!(name in groupRatio)) pricingGroupOrder.push(name)
    groupRatio[name] = normalizeRatio(row.ratio)
    pricingGroupType[name] = row.groupType
    pricingGroupLogoType[name] = row.logoType
    pricingGroupEnabled[name] = row.enabled
    const displayName = row.displayName.trim()
    if (displayName) pricingGroupDisplayName[name] = displayName
    const remark = row.remark.trim()
    if (remark) pricingGroupRemark[name] = remark
    if (row.modelAllowlist !== null) {
      pricingGroupModelAllowlist.set(name, row.modelAllowlist)
    }
    pricingGroupRetryPolicy[name] = {
      mode: row.retryMode,
      retry_times:
        row.retryMode === 'fixed' ? normalizeRetryTimes(row.retryTimes) : 0,
    }
    groupBindings[name] = row.strategyId
  }

  return {
    GroupRatio: JSON.stringify(groupRatio, null, 2),
    PricingGroupType: JSON.stringify(pricingGroupType, null, 2),
    PricingGroupLogoType: JSON.stringify(pricingGroupLogoType, null, 2),
    PricingGroupEnabled: JSON.stringify(pricingGroupEnabled, null, 2),
    PricingGroupDisplayName: JSON.stringify(pricingGroupDisplayName, null, 2),
    PricingGroupRemark: JSON.stringify(pricingGroupRemark, null, 2),
    PricingGroupModelAllowlist: JSON.stringify(
      Object.fromEntries(
        [...pricingGroupModelAllowlist].sort(([left], [right]) =>
          left < right ? -1 : Number(left > right)
        )
      ),
      null,
      2
    ),
    PricingGroupOrder: JSON.stringify(pricingGroupOrder),
    PricingGroupRetryPolicy: JSON.stringify(pricingGroupRetryPolicy, null, 2),
    PricingGroupRoutingStrategy: JSON.stringify(
      {
        strategies: pricingGroupRoutingStrategies,
        group_bindings: groupBindings,
      },
      null,
      2
    ),
  }
}

function groupPricingSignature(
  rows: GroupPricingRow[],
  strategies: StrategyDraft[]
): string {
  const serialized = serializeGroupPricingState(rows, strategies)
  const names = parsePricingGroupOrder(serialized.PricingGroupOrder)
  const routing = parsePricingGroupRoutingConfiguration(
    serialized.PricingGroupRoutingStrategy,
    rows.map((row) => row.name.trim()).filter(Boolean)
  )
  return JSON.stringify({
    ratios: parseRatioMap(serialized.GroupRatio),
    types: parseGroupStringMap(serialized.PricingGroupType),
    logoTypes: parseGroupLogoTypes(serialized.PricingGroupLogoType, names),
    enabled: parsePricingGroupEnabled(
      serialized.PricingGroupEnabled,
      rows.map((row) => row.name.trim()).filter(Boolean)
    ),
    displayNames: parsePricingGroupDisplayName(
      serialized.PricingGroupDisplayName,
      rows.map((row) => row.name.trim()).filter(Boolean)
    ),
    remarks: parseGroupStringMap(
      serialized.PricingGroupRemark,
      rows.map((row) => row.name.trim()).filter(Boolean)
    ),
    modelAllowlist: parsePricingGroupModelAllowlist(
      serialized.PricingGroupModelAllowlist
    ),
    order: names,
    retryPolicies: parsePricingGroupRetryPolicy(
      serialized.PricingGroupRetryPolicy
    ),
    routing,
  })
}

function sourceGroupPricingSignature(
  groupRatio: string,
  pricingGroupType: string,
  pricingGroupLogoType: string,
  pricingGroupEnabled: string,
  pricingGroupDisplayName: string,
  pricingGroupRemark: string,
  pricingGroupModelAllowlist: string,
  pricingGroupOrder: string,
  pricingGroupRetryPolicy: string,
  pricingGroupRoutingStrategy: string
): string {
  const names = getOrderedGroupNames(groupRatio, pricingGroupOrder)
  const configuredPolicies = parsePricingGroupRetryPolicy(
    pricingGroupRetryPolicy
  )
  const routing = parsePricingGroupRoutingConfiguration(
    pricingGroupRoutingStrategy,
    names
  )
  const retryPolicies: Record<string, PricingGroupRetryPolicy> = {}
  for (const name of names) {
    retryPolicies[name] = configuredPolicies[name] ?? {
      mode: 'follow_channels',
      retry_times: 0,
    }
  }
  return JSON.stringify({
    ratios: parseRatioMap(groupRatio),
    types: parseGroupStringMap(pricingGroupType),
    logoTypes: parseGroupLogoTypes(pricingGroupLogoType, names),
    enabled: parsePricingGroupEnabled(pricingGroupEnabled, names),
    displayNames: parsePricingGroupDisplayName(pricingGroupDisplayName, names),
    remarks: parseGroupStringMap(pricingGroupRemark, names),
    modelAllowlist: parsePricingGroupModelAllowlist(pricingGroupModelAllowlist),
    order: names,
    retryPolicies,
    routing,
  })
}

function findPricingGroupMonitor(
  row: GroupPricingRow,
  monitorByName: ReadonlyMap<string, ChannelMonitor>
): ChannelMonitor | null {
  return monitorByName.get(row.name.trim()) ?? null
}

export const GroupRatioVisualEditor = memo(function GroupRatioVisualEditor({
  groupRatio,
  pricingGroupType,
  pricingGroupLogoType,
  pricingGroupEnabled,
  pricingGroupDisplayName,
  pricingGroupRemark,
  pricingGroupModelAllowlist,
  pricingGroupOrder,
  pricingGroupRetryPolicy,
  pricingGroupRoutingStrategy,
  savedGroupRatio,
  isSaving,
  isSaveDisabled,
  saveError,
  onSave,
  onChange,
  onValidationChange,
}: GroupRatioVisualEditorProps) {
  return (
    <GroupPricingTable
      groupRatio={groupRatio}
      pricingGroupType={pricingGroupType}
      pricingGroupLogoType={pricingGroupLogoType}
      pricingGroupEnabled={pricingGroupEnabled}
      pricingGroupDisplayName={pricingGroupDisplayName}
      pricingGroupRemark={pricingGroupRemark}
      pricingGroupModelAllowlist={pricingGroupModelAllowlist}
      pricingGroupOrder={pricingGroupOrder}
      pricingGroupRetryPolicy={pricingGroupRetryPolicy}
      pricingGroupRoutingStrategy={pricingGroupRoutingStrategy}
      savedGroupRatio={savedGroupRatio}
      isSaving={isSaving}
      isSaveDisabled={isSaveDisabled}
      saveError={saveError}
      onSave={onSave}
      onChange={onChange}
      onValidationChange={onValidationChange}
    />
  )
})

function GroupPricingTable({
  groupRatio,
  pricingGroupType,
  pricingGroupLogoType,
  pricingGroupEnabled,
  pricingGroupDisplayName,
  pricingGroupRemark,
  pricingGroupModelAllowlist,
  pricingGroupOrder,
  pricingGroupRetryPolicy,
  pricingGroupRoutingStrategy,
  savedGroupRatio,
  isSaving,
  isSaveDisabled,
  saveError,
  onSave,
  onChange,
  onValidationChange,
}: GroupRatioVisualEditorProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [editorState, setEditorState] = useState<GroupPricingEditorState>(
    () => {
      const groupNames = getOrderedGroupNames(groupRatio, pricingGroupOrder)
      const routingConfiguration = parsePricingGroupRoutingConfiguration(
        pricingGroupRoutingStrategy,
        groupNames
      )
      return {
        rows: buildGroupPricingRows(
          groupRatio,
          pricingGroupType,
          pricingGroupLogoType,
          pricingGroupEnabled,
          pricingGroupDisplayName,
          pricingGroupRemark,
          pricingGroupModelAllowlist,
          pricingGroupOrder,
          pricingGroupRetryPolicy,
          routingConfiguration
        ),
        strategies: strategyDraftsFromConfiguration(routingConfiguration),
      }
    }
  )
  const [monitorEditor, setMonitorEditor] = useState<{
    monitor: ChannelMonitor | null
    pricingGroupName: string
    pricingGroupLabel: string
  } | null>(null)
  const [detailRowId, setDetailRowId] = useState<string | null>(null)
  const [deleteRowId, setDeleteRowId] = useState<string | null>(null)
  const [positionDrafts, setPositionDrafts] = useState<Record<string, string>>(
    {}
  )
  const incomingSignature = sourceGroupPricingSignature(
    groupRatio,
    pricingGroupType,
    pricingGroupLogoType,
    pricingGroupEnabled,
    pricingGroupDisplayName,
    pricingGroupRemark,
    pricingGroupModelAllowlist,
    pricingGroupOrder,
    pricingGroupRetryPolicy,
    pricingGroupRoutingStrategy
  )
  const parsedEditorState = useMemo(() => {
    const groupNames = getOrderedGroupNames(groupRatio, pricingGroupOrder)
    const routingConfiguration = parsePricingGroupRoutingConfiguration(
      pricingGroupRoutingStrategy,
      groupNames
    )
    return {
      rows: buildGroupPricingRows(
        groupRatio,
        pricingGroupType,
        pricingGroupLogoType,
        pricingGroupEnabled,
        pricingGroupDisplayName,
        pricingGroupRemark,
        pricingGroupModelAllowlist,
        pricingGroupOrder,
        pricingGroupRetryPolicy,
        routingConfiguration
      ),
      strategies: strategyDraftsFromConfiguration(routingConfiguration),
    }
  }, [
    groupRatio,
    pricingGroupType,
    pricingGroupLogoType,
    pricingGroupEnabled,
    pricingGroupDisplayName,
    pricingGroupRemark,
    pricingGroupModelAllowlist,
    pricingGroupOrder,
    pricingGroupRetryPolicy,
    pricingGroupRoutingStrategy,
  ])
  const currentEditorState =
    groupPricingSignature(editorState.rows, editorState.strategies) ===
    incomingSignature
      ? editorState
      : parsedEditorState
  const currentRows = currentEditorState.rows
  const currentStrategies = currentEditorState.strategies
  const currentEditorIsValid = useMemo(
    () => groupPricingRowsAreValid(currentRows, currentStrategies),
    [currentRows, currentStrategies]
  )
  useEffect(() => {
    onValidationChange(currentEditorIsValid)
  }, [currentEditorIsValid, onValidationChange])
  const persistedGroupNames = useMemo(
    () => new Set(Object.keys(parseRatioMap(savedGroupRatio))),
    [savedGroupRatio]
  )
  const monitorsQuery = useQuery({
    queryKey: ['channel-monitors'],
    queryFn: getChannelMonitors,
    refetchInterval: 10_000,
  })
  const metricsQuery = useQuery({
    queryKey: ['pricing-group-metrics'],
    queryFn: getPricingGroupMetrics,
    refetchInterval: 3_000,
    refetchIntervalInBackground: false,
  })
  const monitors = monitorsQuery.data ?? EMPTY_CHANNEL_MONITORS
  const metrics = metricsQuery.data ?? EMPTY_PRICING_GROUP_METRICS
  const monitorByName = useMemo(
    () => new Map(monitors.map((monitor) => [monitor.pricing_group, monitor])),
    [monitors]
  )
  const metricsByName = useMemo(
    () => new Map(metrics.map((metric) => [metric.pricing_group, metric])),
    [metrics]
  )
  const detailRow = currentRows.find((row) => row._id === detailRowId) ?? null
  const detailMonitor = detailRow
    ? findPricingGroupMonitor(detailRow, monitorByName)
    : null
  const deleteRow = currentRows.find((row) => row._id === deleteRowId) ?? null

  const updateMonitorMutation = useMutation({
    mutationFn: ({
      monitor,
      enabled,
    }: {
      monitor: ChannelMonitor
      enabled: boolean
    }) => {
      const payload: ChannelMonitorSettingsPayload = {
        test_model: monitor.test_model,
        interval_seconds: monitor.interval_seconds,
        timeout_seconds: monitor.timeout_seconds,
        enabled,
        visible: monitor.visible,
        availability_boost_percent: monitor.availability_boost_percent,
      }
      return updateChannelMonitor(monitor.id, payload)
    },
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['channel-monitors'] }),
        queryClient.invalidateQueries({ queryKey: ['group-status'] }),
      ])
    },
    onError: (error) => toast.error(error.message || '更新监控失败'),
  })

  const runMonitorMutation = useMutation({
    mutationFn: runChannelMonitor,
    onSuccess: async (result) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['channel-monitors'] }),
        queryClient.invalidateQueries({ queryKey: ['group-status'] }),
      ])
      if (result.result.success) toast.success('可用性测试成功')
      else toast.error('可用性测试失败')
    },
    onError: (error) => toast.error(error.message || '可用性测试失败'),
  })

  const emitState = useCallback(
    (nextRows: GroupPricingRow[], nextStrategies: StrategyDraft[]) => {
      setEditorState({ rows: nextRows, strategies: nextStrategies })
      setPositionDrafts({})
      const serialized = serializeGroupPricingState(nextRows, nextStrategies)
      onChange('GroupRatio', serialized.GroupRatio)
      onChange('PricingGroupType', serialized.PricingGroupType)
      onChange('PricingGroupLogoType', serialized.PricingGroupLogoType)
      onChange('PricingGroupEnabled', serialized.PricingGroupEnabled)
      onChange('PricingGroupDisplayName', serialized.PricingGroupDisplayName)
      onChange('PricingGroupRemark', serialized.PricingGroupRemark)
      onChange(
        'PricingGroupModelAllowlist',
        serialized.PricingGroupModelAllowlist
      )
      onChange('PricingGroupOrder', serialized.PricingGroupOrder)
      onChange('PricingGroupRetryPolicy', serialized.PricingGroupRetryPolicy)
      onChange(
        'PricingGroupRoutingStrategy',
        serialized.PricingGroupRoutingStrategy
      )
    },
    [onChange]
  )

  const updateRow = useCallback(
    <Field extends Exclude<keyof GroupPricingRow, '_id' | 'identityName'>>(
      id: string,
      field: Field,
      value: GroupPricingRow[Field]
    ) => {
      const nextRows = currentRows.map((row) => {
        if (row._id !== id) return row
        if (field === 'name' && row.identityName.trim() !== '') return row
        return { ...row, [field]: value }
      })
      if (nextRows.every((row, index) => row === currentRows[index])) return
      emitState(nextRows, currentStrategies)
    },
    [currentRows, currentStrategies, emitState]
  )

  const addRow = useCallback(() => {
    const existingNames = new Set(currentRows.map((row) => row.name))
    let index = 1
    let name = `group_${index}`
    while (existingNames.has(name)) {
      index += 1
      name = `group_${index}`
    }
    emitState(
      [
        ...currentRows,
        {
          _id: createGroupPricingId(),
          identityName: '',
          groupType: 'normal',
          logoType: CHANNEL_TYPE_ADVANCED_CUSTOM,
          name,
          displayName: '',
          remark: '',
          modelAllowlist: null,
          enabled: true,
          ratio: '1',
          retryMode: 'follow_channels',
          retryTimes: '0',
          strategyId: currentStrategies[0]?.id ?? '',
        },
      ],
      currentStrategies
    )
  }, [currentRows, currentStrategies, emitState])

  const updateStrategy = useCallback(
    (
      draftId: string,
      field:
        | 'name'
        | 'minMultiplier'
        | 'maxMultiplier'
        | keyof StrategyWeightDraft,
      value: string
    ) => {
      const nextStrategies = currentStrategies.map((strategy) =>
        strategy._id === draftId ? { ...strategy, [field]: value } : strategy
      )
      emitState(currentRows, nextStrategies)
    },
    [currentRows, currentStrategies, emitState]
  )

  const addStrategy = useCallback(() => {
    const existingIds = new Set(
      currentStrategies.map((strategy) => strategy.id)
    )
    const existingNames = new Set(
      currentStrategies.map((strategy) => strategy.name.trim())
    )
    let index = 1
    let id = `strategy_${index}`
    while (existingIds.has(id)) {
      index += 1
      id = `strategy_${index}`
    }
    let name = '新策略'
    let nameIndex = 2
    while (existingNames.has(name)) {
      name = `新策略 ${nameIndex}`
      nameIndex += 1
    }
    emitState(currentRows, [
      ...currentStrategies,
      {
        _id: createStrategyDraftId(),
        id,
        name,
        minMultiplier: '',
        maxMultiplier: '',
        priceWeight: '40',
        availabilityWeight: '40',
        loadWeight: '20',
        ttftWeight: '0',
        recentTestTTFTWeight: '0',
        iqTestConfidenceWeight: '0',
      },
    ])
  }, [currentRows, currentStrategies, emitState])

  const removeStrategy = useCallback(
    (draftId: string) => {
      const strategy = currentStrategies.find((item) => item._id === draftId)
      if (!strategy) return
      if (currentRows.some((row) => row.strategyId === strategy.id)) {
        toast.error('该策略仍被定价分组使用，请先修改分组策略')
        return
      }
      if (currentStrategies.length <= 1) {
        toast.error('至少需要保留一个策略')
        return
      }
      emitState(
        currentRows,
        currentStrategies.filter((item) => item._id !== draftId)
      )
    },
    [currentRows, currentStrategies, emitState]
  )

  const removeRow = useCallback(
    (id: string) => {
      emitState(
        currentRows.filter((row) => row._id !== id),
        currentStrategies
      )
    },
    [currentRows, currentStrategies, emitState]
  )

  const moveRowToPosition = useCallback(
    (id: string, position: number) => {
      const sourceIndex = currentRows.findIndex((row) => row._id === id)
      const targetIndex = position - 1
      if (
        sourceIndex < 0 ||
        targetIndex < 0 ||
        targetIndex >= currentRows.length ||
        sourceIndex === targetIndex
      ) {
        return
      }
      const nextRows = [...currentRows]
      const [moved] = nextRows.splice(sourceIndex, 1)
      nextRows.splice(targetIndex, 0, moved)
      emitState(nextRows, currentStrategies)
    },
    [currentRows, currentStrategies, emitState]
  )

  const commitRowPosition = useCallback(
    (rowId: string, fallbackPosition: number) => {
      const draft = positionDrafts[rowId]
      setPositionDrafts((current) => {
        if (!(rowId in current)) return current
        const next = { ...current }
        delete next[rowId]
        return next
      })
      if (draft === undefined || draft.trim() === '') return
      const position = Number(draft)
      if (
        !Number.isInteger(position) ||
        position < 1 ||
        position > currentRows.length
      ) {
        return
      }
      if (position !== fallbackPosition) {
        moveRowToPosition(rowId, position)
      }
    },
    [currentRows.length, moveRowToPosition, positionDrafts]
  )

  const duplicateNames = useMemo(() => {
    const counts = new Map<string, number>()
    for (const row of currentRows) {
      const name = row.name.trim()
      if (!name) continue
      counts.set(name, (counts.get(name) ?? 0) + 1)
    }
    return [...counts.entries()]
      .filter(([, count]) => count > 1)
      .map(([name]) => name)
  }, [currentRows])
  const hasEmptyName = currentRows.some((row) => row.name.trim() === '')
  const hasInvalidRatio = currentRows.some(
    (row) => !isValidGroupRatio(row.ratio)
  )
  const hasInvalidRetryTimes = currentRows.some(
    (row) =>
      row.retryMode === 'fixed' && !isValidFixedRetryTimes(row.retryTimes)
  )
  const hasEmptyModelAllowlist = currentRows.some(
    (row) => row.modelAllowlist?.length === 0
  )
  const hasEmptyStrategyName = currentStrategies.some(
    (strategy) => strategy.name.trim() === ''
  )
  const duplicateStrategyNames = useMemo(() => {
    const counts = new Map<string, number>()
    for (const strategy of currentStrategies) {
      const name = strategy.name.trim()
      if (!name) continue
      counts.set(name, (counts.get(name) ?? 0) + 1)
    }
    return new Set(
      [...counts.entries()]
        .filter(([, count]) => count > 1)
        .map(([name]) => name)
    )
  }, [currentStrategies])
  const strategyIds = useMemo(
    () => new Set(currentStrategies.map((strategy) => strategy.id)),
    [currentStrategies]
  )
  const hasInvalidStrategyBinding = currentRows.some(
    (row) => !strategyIds.has(row.strategyId)
  )
  const strategySelectItems = useMemo(
    () =>
      currentStrategies.map((strategy) => ({
        value: strategy.id,
        label: strategy.name.trim() || '未命名策略',
      })),
    [currentStrategies]
  )

  return (
    <>
      <Card className={sectionCardClassName}>
        <CardHeader className={sectionHeaderClassName}>
          <div className='flex flex-wrap items-center justify-end gap-3'>
            <Button onClick={addRow} size='sm'>
              <HugeiconsIcon icon={Add01Icon} data-icon='inline-start' />
              {t('Add group')}
            </Button>
          </div>
        </CardHeader>
        <CardContent>
          <div className='space-y-3'>
            <StaticDataTable
              className='w-full'
              tableClassName='w-max min-w-[106rem] table-fixed'
              data={currentRows}
              getRowKey={(row) => row._id}
              emptyClassName='text-muted-foreground h-20 text-sm'
              emptyContent={t('No groups yet. Add a group to get started.')}
              columns={[
                {
                  id: 'order',
                  header: '顺序',
                  className: 'w-20',
                  cellClassName: 'w-20',
                  cell: (row, index) => {
                    const orderLabel = `调整 ${row.name || '未命名分组'} 顺序`
                    return (
                      <Input
                        type='number'
                        min={1}
                        max={currentRows.length}
                        step={1}
                        inputMode='numeric'
                        value={positionDrafts[row._id] ?? String(index + 1)}
                        disabled={currentRows.length <= 1}
                        aria-label={orderLabel}
                        title={orderLabel}
                        className='w-16 px-1 text-center font-semibold tabular-nums'
                        onChange={(event) => {
                          setPositionDrafts((current) => ({
                            ...current,
                            [row._id]: event.target.value,
                          }))
                        }}
                        onBlur={() => commitRowPosition(row._id, index + 1)}
                        onKeyDown={(event) => {
                          if (event.key === 'Enter') {
                            event.currentTarget.blur()
                          }
                        }}
                      />
                    )
                  },
                },
                {
                  id: 'group',
                  header: t('Group name'),
                  className: 'w-36',
                  cellClassName: 'w-36',
                  cell: (row) => {
                    return (
                      <Input
                        value={row.name}
                        disabled={row.identityName.trim() !== ''}
                        title={
                          row.identityName.trim() !== ''
                            ? t('Group name cannot be changed when editing.')
                            : undefined
                        }
                        onChange={(event) =>
                          updateRow(row._id, 'name', event.target.value)
                        }
                        aria-invalid={
                          !row.name.trim() ||
                          duplicateNames.includes(row.name.trim())
                        }
                      />
                    )
                  },
                },
                {
                  id: 'logoType',
                  header: '分组类型',
                  className: 'w-24',
                  cellClassName: 'w-24',
                  cell: (row) => (
                    <GroupLogoSelect
                      compact
                      name={row.name}
                      value={row.logoType}
                      onChange={(value) =>
                        updateRow(row._id, 'logoType', value)
                      }
                    />
                  ),
                },
                {
                  id: 'groupType',
                  header: '计费类型',
                  className: 'w-32',
                  cellClassName: 'w-32',
                  cell: (row) => (
                    <GroupTypeSelect
                      name={row.name}
                      value={row.groupType}
                      onChange={(value) =>
                        updateRow(row._id, 'groupType', value)
                      }
                    />
                  ),
                },
                {
                  id: 'displayName',
                  header: t('Display name'),
                  className: 'w-44',
                  cellClassName: 'w-44',
                  cell: (row) => (
                    <Input
                      value={row.displayName}
                      placeholder={row.name}
                      maxLength={255}
                      aria-label={`${row.name || '未命名分组'}显示名称`}
                      onChange={(event) =>
                        updateRow(row._id, 'displayName', event.target.value)
                      }
                    />
                  ),
                },
                {
                  id: 'remark',
                  header: '备注',
                  className: 'w-52',
                  cellClassName: 'w-52',
                  cell: (row) => (
                    <Input
                      value={row.remark}
                      maxLength={255}
                      placeholder='可选'
                      aria-label={`${row.name || '未命名分组'}备注`}
                      onChange={(event) =>
                        updateRow(row._id, 'remark', event.target.value)
                      }
                    />
                  ),
                },
                {
                  id: 'ratio',
                  header: t('Ratio'),
                  className: 'w-20',
                  cellClassName: 'w-20',
                  cell: (row) => (
                    <Input
                      type='number'
                      min={0}
                      step={0.1}
                      value={row.ratio}
                      aria-invalid={!isValidGroupRatio(row.ratio)}
                      onChange={(event) =>
                        updateRow(row._id, 'ratio', event.target.value)
                      }
                    />
                  ),
                },
                {
                  id: 'usage',
                  header: '用量',
                  className: 'w-36',
                  cellClassName: 'w-36',
                  cell: (row) => (
                    <GroupUsageCell
                      metrics={metricsByName.get(row.name.trim())}
                      isLoading={metricsQuery.isLoading}
                    />
                  ),
                },
                {
                  id: 'channels',
                  header: '渠道数',
                  className: 'w-32',
                  cellClassName: 'w-32',
                  cell: (row) => (
                    <GroupChannelCountCell
                      metrics={metricsByName.get(row.name.trim())}
                      isLoading={metricsQuery.isLoading}
                    />
                  ),
                },
                {
                  id: 'activity',
                  header: (
                    <TooltipProvider>
                      <Tooltip>
                        <TooltipTrigger
                          render={
                            <span className='inline-flex cursor-help items-center gap-1' />
                          }
                        >
                          活跃
                          <HugeiconsIcon
                            icon={InformationCircleIcon}
                            aria-hidden='true'
                            className='size-3.5'
                          />
                        </TooltipTrigger>
                        <TooltipContent className='max-w-xs whitespace-normal'>
                          活跃用户：当前正在处理请求的去重用户数；活跃连接：当前正在处理的请求数。请求完成或超时后会移除。
                        </TooltipContent>
                      </Tooltip>
                    </TooltipProvider>
                  ),
                  className: 'w-24',
                  cellClassName: 'w-24',
                  cell: (row) => (
                    <GroupActivityCell
                      metrics={metricsByName.get(row.name.trim())}
                      isLoading={metricsQuery.isLoading}
                    />
                  ),
                },
                {
                  id: 'retries',
                  header: '重试次数',
                  className: 'w-50',
                  cellClassName: 'w-50',
                  cell: (row) => (
                    <RetryPolicyControl
                      mode={row.retryMode}
                      retryTimes={row.retryTimes}
                      isInvalid={
                        row.retryMode === 'fixed' &&
                        !isValidFixedRetryTimes(row.retryTimes)
                      }
                      onModeChange={(value) =>
                        updateRow(row._id, 'retryMode', value)
                      }
                      onRetryTimesChange={(value) =>
                        updateRow(row._id, 'retryTimes', value)
                      }
                    />
                  ),
                },
                {
                  id: 'monitor',
                  header: '分组监控',
                  className: 'w-50',
                  cellClassName: 'w-50',
                  cell: (row) => {
                    const groupName = row.name.trim()
                    const monitor = findPricingGroupMonitor(row, monitorByName)
                    return (
                      <PricingGroupMonitorControl
                        groupName={groupName || '未命名分组'}
                        monitor={monitor}
                        isPersisted={
                          groupName !== '' &&
                          persistedGroupNames.has(groupName) &&
                          !duplicateNames.includes(groupName)
                        }
                        isLoading={monitorsQuery.isLoading}
                        hasError={monitorsQuery.isError}
                        isUpdating={
                          updateMonitorMutation.isPending &&
                          updateMonitorMutation.variables?.monitor.id ===
                            monitor?.id
                        }
                        onConfigure={() => {
                          if (!groupName) return
                          setMonitorEditor({
                            monitor,
                            pricingGroupName: groupName,
                            pricingGroupLabel:
                              row.displayName.trim() || groupName,
                          })
                        }}
                        onRetry={() => void monitorsQuery.refetch()}
                        onToggleEnabled={(enabled) => {
                          if (monitor) {
                            updateMonitorMutation.mutate({ monitor, enabled })
                          }
                        }}
                      />
                    )
                  },
                },
                {
                  id: 'strategy',
                  header: '策略',
                  className: 'w-18',
                  cellClassName: 'w-18',
                  cell: (row) => (
                    <Select
                      items={strategySelectItems}
                      value={row.strategyId}
                      onValueChange={(value) => {
                        if (value) updateRow(row._id, 'strategyId', value)
                      }}
                    >
                      <SelectTrigger>
                        <SelectValue placeholder='选择策略' />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectGroup>
                          {currentStrategies.map((strategy) => (
                            <SelectItem key={strategy.id} value={strategy.id}>
                              {strategy.name.trim() || '未命名策略'}
                            </SelectItem>
                          ))}
                        </SelectGroup>
                      </SelectContent>
                    </Select>
                  ),
                },
                {
                  id: 'actions',
                  header: t('Actions'),
                  className: 'w-30 text-right',
                  cellClassName: 'w-30 text-right',
                  cell: (row) => {
                    const monitor = findPricingGroupMonitor(row, monitorByName)
                    const isRunning =
                      runMonitorMutation.isPending &&
                      runMonitorMutation.variables === monitor?.id
                    return (
                      <div className='flex justify-end gap-1'>
                        <Button
                          type='button'
                          variant='ghost'
                          size='sm'
                          disabled={!monitor || isRunning}
                          onClick={() => {
                            if (monitor) runMonitorMutation.mutate(monitor.id)
                          }}
                          aria-label='测试'
                        >
                          {isRunning && <Spinner data-icon='inline-start' />}
                          测试
                        </Button>
                        <Button
                          type='button'
                          variant='ghost'
                          size='sm'
                          onClick={() => setDetailRowId(row._id)}
                          disabled={!row.name.trim()}
                          aria-label='编辑'
                        >
                          编辑
                        </Button>
                        <Button
                          type='button'
                          variant='ghost'
                          size='sm'
                          onClick={() => setDeleteRowId(row._id)}
                          aria-label={t('Delete')}
                        >
                          <HugeiconsIcon icon={Delete02Icon} />
                        </Button>
                      </div>
                    )
                  },
                },
              ]}
            />

            <div className='rounded-md border border-dashed'>
              <div className='bg-muted/10 flex items-center justify-between border-b px-4 py-3'>
                <div>
                  <div className='text-sm font-semibold'>策略设置</div>
                  <div className='text-muted-foreground text-xs'>
                    按相对权重计分，权重为 0
                    的项目不参与评分。倍率留空表示无限制，超出范围的渠道得分为
                    0。
                  </div>
                </div>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  onClick={addStrategy}
                >
                  <HugeiconsIcon icon={Add01Icon} data-icon='inline-start' />
                  添加策略
                </Button>
              </div>
              <div className='space-y-3 p-4'>
                {currentStrategies.map((strategy) => {
                  const percentages = strategyWeightPercentages(strategy)
                  const validRange = validMultiplierBounds(
                    strategy.minMultiplier,
                    strategy.maxMultiplier
                  )
                  return (
                    <div
                      key={strategy._id}
                      className='grid items-end gap-3 rounded-md border p-3 sm:grid-cols-2 lg:grid-cols-6'
                    >
                      <div className='space-y-1 sm:col-span-2 lg:col-span-3'>
                        <Label className='text-xs'>名称</Label>
                        <Input
                          value={strategy.name}
                          aria-invalid={
                            strategy.name.trim() === '' ||
                            duplicateStrategyNames.has(strategy.name.trim())
                          }
                          onChange={(event) =>
                            updateStrategy(
                              strategy._id,
                              'name',
                              event.target.value
                            )
                          }
                        />
                      </div>
                      {(
                        [
                          ['最低倍率', 'minMultiplier'],
                          ['最高倍率', 'maxMultiplier'],
                        ] as const
                      ).map(([label, field]) => (
                        <div key={field} className='space-y-1'>
                          <Label className='text-xs'>{label}</Label>
                          <Input
                            type='number'
                            min={0}
                            step='any'
                            placeholder='无限制'
                            value={strategy[field]}
                            aria-label={`${strategy.name} ${label}`}
                            aria-invalid={!validRange}
                            onChange={(event) =>
                              updateStrategy(
                                strategy._id,
                                field,
                                event.target.value
                              )
                            }
                          />
                        </div>
                      ))}
                      <Button
                        className='justify-self-end'
                        type='button'
                        variant='ghost'
                        size='icon'
                        aria-label='删除策略'
                        title='删除策略'
                        onClick={() => removeStrategy(strategy._id)}
                      >
                        <HugeiconsIcon icon={Delete02Icon} />
                      </Button>
                      {!validRange && (
                        <p
                          role='alert'
                          className='text-destructive col-span-full text-xs'
                        >
                          倍率必须为非负数，且最低倍率不能超过最高倍率。
                        </p>
                      )}
                      {STRATEGY_WEIGHT_FIELDS.map(([label, field]) => (
                        <div key={field} className='space-y-1'>
                          <Label className='text-xs'>{label}权重</Label>
                          <Input
                            type='number'
                            min={0}
                            step='any'
                            value={strategy[field]}
                            aria-label={`${strategy.name} ${label}权重`}
                            onChange={(event) =>
                              updateStrategy(
                                strategy._id,
                                field,
                                event.target.value
                              )
                            }
                          />
                        </div>
                      ))}
                      {percentages ? (
                        <div className='text-muted-foreground col-span-full text-xs'>
                          评分占比：
                          {percentages
                            .map((p) => `${Number(p.toFixed(2))}%`)
                            .join(' / ')}
                        </div>
                      ) : (
                        <p className='text-destructive col-span-full text-xs'>
                          每项权重都要填写非负数，且至少一项大于 0。
                        </p>
                      )}
                    </div>
                  )
                })}
              </div>
            </div>

            {saveError && !detailRow && (
              <p className='text-destructive text-sm' role='alert'>
                {saveError}
              </p>
            )}
            {monitorsQuery.isError && (
              <p className='text-destructive text-sm'>
                分组监控加载失败：{monitorsQuery.error.message}
              </p>
            )}

            {metricsQuery.isError && (
              <p className='text-destructive text-sm'>
                分组指标加载失败：{metricsQuery.error.message}
              </p>
            )}

            {duplicateNames.length > 0 && (
              <p className='text-destructive text-sm'>
                {t('Duplicate group names: {{names}}', {
                  names: duplicateNames.join(', '),
                })}
              </p>
            )}
            {hasEmptyName && (
              <p className='text-destructive text-sm'>分组名称不能为空</p>
            )}
            {hasInvalidRatio && (
              <p className='text-destructive text-sm'>
                倍率必须是大于等于 0 的数值
              </p>
            )}
            {hasInvalidRetryTimes && (
              <p className='text-destructive text-sm'>
                固定重试次数必须是 0 到 100 之间的整数
              </p>
            )}
            {hasEmptyModelAllowlist && (
              <p className='text-destructive text-sm'>
                开启模型白名单的分组必须至少选择一个模型。
              </p>
            )}
            {(hasEmptyStrategyName || duplicateStrategyNames.size > 0) && (
              <p className='text-destructive text-sm'>
                策略名称不能为空或重复。
              </p>
            )}
            {hasInvalidStrategyBinding && (
              <p className='text-destructive text-sm'>
                每个定价分组都必须选择一个有效策略
              </p>
            )}
          </div>
        </CardContent>
      </Card>

      <ChannelMonitorSheet
        open={monitorEditor !== null}
        monitor={monitorEditor?.monitor ?? null}
        pricingGroupName={monitorEditor?.pricingGroupName ?? ''}
        pricingGroupLabel={monitorEditor?.pricingGroupLabel}
        onOpenChange={(open) => {
          if (!open) setMonitorEditor(null)
        }}
      />

      <GroupDetailSheet
        row={detailRow}
        monitor={detailMonitor}
        isSaving={isSaving}
        isSaveDisabled={isSaveDisabled}
        saveError={saveError}
        onSave={() => onSave(() => setDetailRowId(null))}
        onOpenChange={(open) => {
          if (!open && !isSaving) setDetailRowId(null)
        }}
        onChange={(field, value) => {
          if (!detailRow) return
          updateRow(detailRow._id, field, value)
        }}
        onModelAllowlistChange={(models) => {
          if (!detailRow) return
          updateRow(detailRow._id, 'modelAllowlist', models)
        }}
        isPersisted={
          detailRow !== null &&
          persistedGroupNames.has(detailRow.name.trim()) &&
          !duplicateNames.includes(detailRow.name.trim())
        }
        nameInvalid={
          detailRow !== null &&
          (!detailRow.name.trim() ||
            duplicateNames.includes(detailRow.name.trim()))
        }
      />

      <ConfirmDialog
        open={deleteRow !== null}
        onOpenChange={(open) => {
          if (!open) setDeleteRowId(null)
        }}
        title='确认删除分组？'
        desc={
          deleteRow
            ? `删除“${deleteRow.name || '未命名分组'}”后，保存设置将同时移除该分组的监控配置和历史记录。`
            : ''
        }
        destructive
        confirmText='删除'
        handleConfirm={() => {
          if (!deleteRow) return
          removeRow(deleteRow._id)
          setDeleteRowId(null)
        }}
      />
    </>
  )
}

function formatMetricTokens(tokens: number): string {
  if (!Number.isFinite(tokens)) return '-'
  const absolute = Math.abs(tokens)
  let divisor = 1
  let suffix = ''
  if (absolute >= 1_000_000_000) {
    divisor = 1_000_000_000
    suffix = 'B'
  } else if (absolute >= 1_000_000) {
    divisor = 1_000_000
    suffix = 'M'
  } else if (absolute >= 1_000) {
    divisor = 1_000
    suffix = 'K'
  }
  const value = tokens / divisor
  let digits = 2
  if (Math.abs(value) >= 100) {
    digits = 0
  } else if (Math.abs(value) >= 10) {
    digits = 1
  }
  return `${Number(value.toFixed(digits))}${suffix}`
}

type GroupMetricCellProps = {
  metrics?: PricingGroupMetrics
  isLoading: boolean
}

function GroupUsageCell(props: GroupMetricCellProps) {
  if (props.isLoading) {
    return <span className='text-muted-foreground text-xs'>加载中...</span>
  }
  if (!props.metrics) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }
  return (
    <div className='space-y-0.5 text-xs leading-5'>
      <div>
        <span className='text-muted-foreground'>今日：</span>
        <span className='font-medium'>
          {formatMetricTokens(props.metrics.usage.today.tokens)}/
          {formatQuota(props.metrics.usage.today.quota)}
        </span>
      </div>
      <div>
        <span className='text-muted-foreground'>昨日：</span>
        <span className='font-medium'>
          {formatMetricTokens(props.metrics.usage.yesterday.tokens)}/
          {formatQuota(props.metrics.usage.yesterday.quota)}
        </span>
      </div>
      <div>
        <span className='text-muted-foreground'>累计：</span>
        <span className='font-medium'>
          {formatMetricTokens(props.metrics.usage.total.tokens)}/
          {formatQuota(props.metrics.usage.total.quota)}
        </span>
      </div>
    </div>
  )
}

function GroupChannelCountCell(props: GroupMetricCellProps) {
  if (props.isLoading) {
    return <span className='text-muted-foreground text-xs'>加载中...</span>
  }
  if (!props.metrics) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }
  return (
    <div className='space-y-0.5 text-xs leading-5'>
      <div>
        <span className='text-muted-foreground'>可用：</span>
        <span className='font-semibold'>
          {props.metrics.channels.available}个渠道
        </span>
      </div>
      <div>
        <span className='text-muted-foreground'>总量：</span>
        <span className='font-medium'>
          {props.metrics.channels.total}个渠道
        </span>
      </div>
    </div>
  )
}

function GroupActivityCell(props: GroupMetricCellProps) {
  if (props.isLoading) {
    return <span className='text-muted-foreground text-xs'>加载中...</span>
  }
  if (!props.metrics) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }
  return (
    <div
      className='text-xs leading-5 font-medium'
      title='连接数按当前正在处理的请求统计'
    >
      <div>{`活跃用户${props.metrics.activity.users}`}</div>
      <div>{`活跃连接${props.metrics.activity.connections}`}</div>
    </div>
  )
}

const GroupLogoSelect = memo(function GroupLogoSelect(props: {
  name: string
  value: number
  compact?: boolean
  onChange: (value: number) => void
}) {
  const { t } = useTranslation()
  const label = t(getChannelTypeLabel(props.value))
  return (
    <Select
      items={CHANNEL_TYPE_OPTIONS}
      value={props.value}
      onValueChange={(value) => {
        if (value !== null) props.onChange(value)
      }}
    >
      <SelectTrigger
        id={props.compact ? undefined : 'group-detail-logo'}
        className={props.compact ? 'w-16' : 'w-full'}
        aria-label={`${props.name || '未命名分组'} 分组类型（Logo） ${label}`}
        title={label}
      >
        <SelectValue>
          {getLobeIcon(`${getChannelTypeIcon(props.value)}.Color`, 16)}
          {!props.compact && label}
        </SelectValue>
      </SelectTrigger>
      <SelectContent
        align='start'
        alignItemWithTrigger={false}
        className='max-h-80 min-w-64'
      >
        <SelectGroup>
          {CHANNEL_TYPE_OPTIONS.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {getLobeIcon(`${getChannelTypeIcon(option.value)}.Color`, 16)}
              {t(option.label)}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
})

function GroupTypeSelect(props: {
  name: string
  value: PricingGroupType
  onChange: (value: PricingGroupType) => void
}) {
  return (
    <Select
      items={GROUP_TYPE_ITEMS}
      value={props.value}
      onValueChange={(value) => value && props.onChange(value)}
    >
      <SelectTrigger className='w-full' aria-label={`${props.name} 计费类型`}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {GROUP_TYPE_ITEMS.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

type GroupDetailSheetProps = {
  row: GroupPricingRow | null
  monitor: ChannelMonitor | null
  onOpenChange: (open: boolean) => void
  onChange: (
    field:
      | 'name'
      | 'groupType'
      | 'logoType'
      | 'displayName'
      | 'remark'
      | 'enabled'
      | 'ratio'
      | 'retryMode'
      | 'retryTimes',
    value: string | boolean | number
  ) => void
  onModelAllowlistChange: (models: string[] | null) => void
  isPersisted: boolean
  nameInvalid: boolean
  isSaving: boolean
  isSaveDisabled: boolean
  saveError?: string
  onSave: () => void
}

function GroupDetailSheet(props: GroupDetailSheetProps) {
  const { t } = useTranslation()
  const name = props.row?.name ?? ''
  const displayName = props.row?.displayName.trim() || name.trim()

  return (
    <Sheet open={props.row !== null} onOpenChange={props.onOpenChange}>
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('sm:max-w-lg')}
      >
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>编辑{displayName ? `：${displayName}` : ''}</SheetTitle>
          <SheetDescription>
            修改分组状态、模型白名单、倍率、重试和监控设置。
          </SheetDescription>
        </SheetHeader>

        {props.row && (
          <div className={sideDrawerFormClassName('gap-5')}>
            <div className='flex items-center justify-between gap-4 rounded-md border px-3 py-3'>
              <div className='min-w-0 space-y-0.5'>
                <Label htmlFor='group-detail-enabled'>启用分组</Label>
                <p className='text-muted-foreground text-xs'>
                  关闭后，该分组不会提供给用户，也不会参与 API
                  请求调度；现有配置和监控数据会保留。
                </p>
              </div>
              <Switch
                id='group-detail-enabled'
                checked={props.row.enabled}
                onCheckedChange={(checked) =>
                  props.onChange('enabled', checked)
                }
              />
            </div>
            <div className='space-y-2'>
              <Label htmlFor='group-detail-logo'>分组类型（Logo）</Label>
              <GroupLogoSelect
                name={name}
                value={props.row.logoType}
                onChange={(value) => props.onChange('logoType', value)}
              />
              <p className='text-muted-foreground text-xs'>
                仅用于控制台的分组图标，不影响渠道路由和计费。
              </p>
            </div>
            <div className='space-y-2'>
              <Label>计费类型</Label>
              <GroupTypeSelect
                name={name}
                value={props.row.groupType}
                onChange={(value) => props.onChange('groupType', value)}
              />
              <p className='text-muted-foreground text-xs'>
                普通分组扣除钱包余额。订阅专属分组仅向持有对应订阅的用户开放，按分组倍率扣除订阅额度。
              </p>
            </div>
            <div className='space-y-2'>
              <Label htmlFor='group-detail-name'>{t('Group name')}</Label>
              <Input
                id='group-detail-name'
                value={props.row.name}
                disabled={props.row.identityName.trim() !== ''}
                title={
                  props.row.identityName.trim() !== ''
                    ? t('Group name cannot be changed when editing.')
                    : undefined
                }
                aria-invalid={props.nameInvalid}
                onChange={(event) => props.onChange('name', event.target.value)}
              />
            </div>
            <div className='space-y-2'>
              <Label htmlFor='group-detail-display-name'>
                {t('Display name')}
              </Label>
              <Input
                id='group-detail-display-name'
                value={props.row.displayName}
                placeholder={name.trim()}
                maxLength={255}
                onChange={(event) =>
                  props.onChange('displayName', event.target.value)
                }
              />
            </div>
            <div className='space-y-2'>
              <Label htmlFor='group-detail-remark'>备注</Label>
              <Textarea
                id='group-detail-remark'
                rows={3}
                maxLength={255}
                value={props.row.remark}
                placeholder='在创建 API Key 时展示给用户'
                onChange={(event) =>
                  props.onChange('remark', event.target.value)
                }
              />
              <p className='text-muted-foreground text-xs'>
                备注会显示在用户创建 API Key 时的分组选项中。
              </p>
            </div>
            <div className='space-y-2'>
              <Label>重试次数</Label>
              <RetryPolicyControl
                mode={props.row.retryMode}
                retryTimes={props.row.retryTimes}
                isInvalid={
                  props.row.retryMode === 'fixed' &&
                  !isValidFixedRetryTimes(props.row.retryTimes)
                }
                onModeChange={(value) => props.onChange('retryMode', value)}
                onRetryTimesChange={(value) =>
                  props.onChange('retryTimes', value)
                }
              />
              <p className='text-muted-foreground text-xs'>
                固定模式表示首次请求失败后允许再次尝试的次数；跟随渠道模式按当前可用渠道数与各渠道可重试次数之和计算。API
                Key 不再单独覆盖分组重试预算。
              </p>
            </div>
            <div className='space-y-2'>
              <Label htmlFor='group-detail-ratio'>{t('Ratio')}</Label>
              <Input
                id='group-detail-ratio'
                type='number'
                min={0}
                step={0.1}
                value={props.row.ratio}
                aria-invalid={!isValidGroupRatio(props.row.ratio)}
                onChange={(event) =>
                  props.onChange('ratio', event.target.value)
                }
              />
            </div>
            <PricingGroupModelAllowlistField
              groupName={props.isPersisted ? name.trim() : null}
              value={props.row.modelAllowlist}
              onChange={props.onModelAllowlistChange}
            />
            <Separator />
            <section className='flex flex-col gap-3'>
              <ChannelMonitorFormCard
                monitor={props.monitor}
                pricingGroupName={props.row.name.trim()}
                pricingGroupLabel={
                  props.row.displayName.trim() || props.row.name.trim()
                }
                disabled={!props.isPersisted}
              />
              {!props.isPersisted && (
                <p className='text-muted-foreground text-xs'>
                  请先保存分组后配置监控。
                </p>
              )}
            </section>
          </div>
        )}
        {props.saveError && (
          <p
            className='text-destructive px-4 pb-3 text-sm sm:px-6'
            role='alert'
          >
            {props.saveError}
          </p>
        )}
        <SheetFooter className={sideDrawerFooterClassName()}>
          <Button
            type='button'
            variant='outline'
            onClick={() => props.onOpenChange(false)}
            disabled={props.isSaving}
          >
            {t('Close')}
          </Button>
          <Button
            type='button'
            onClick={props.onSave}
            disabled={props.isSaveDisabled}
          >
            {props.isSaving ? t('Saving...') : t('Save')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}

type RetryPolicyControlProps = {
  mode: PricingGroupRetryMode
  retryTimes: string
  isInvalid: boolean
  onModeChange: (value: PricingGroupRetryMode) => void
  onRetryTimesChange: (value: string) => void
}

function RetryPolicyControl(props: RetryPolicyControlProps) {
  return (
    <div className='flex min-w-0 items-center gap-2'>
      <Select
        items={RETRY_MODE_ITEMS}
        value={props.mode}
        onValueChange={(value) => {
          if (value === 'fixed' || value === 'follow_channels') {
            props.onModeChange(value)
          }
        }}
      >
        <SelectTrigger className='w-40'>
          <SelectValue />
        </SelectTrigger>
        <SelectContent alignItemWithTrigger={false}>
          <SelectGroup>
            <SelectItem value='fixed'>固定次数</SelectItem>
            <SelectItem value='follow_channels'>跟随渠道</SelectItem>
          </SelectGroup>
        </SelectContent>
      </Select>
      {props.mode === 'fixed' && (
        <Input
          type='number'
          min={0}
          max={MAX_GROUP_RETRY_TIMES}
          step={1}
          value={props.retryTimes}
          aria-invalid={props.isInvalid}
          onChange={(event) => props.onRetryTimesChange(event.target.value)}
          onBlur={() =>
            props.onRetryTimesChange(
              String(normalizeRetryTimes(props.retryTimes))
            )
          }
          aria-label='固定重试次数'
          className='w-20 tabular-nums'
        />
      )}
    </div>
  )
}
