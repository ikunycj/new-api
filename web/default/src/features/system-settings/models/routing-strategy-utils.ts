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
import type { PricingGroupCatalog, PricingGroupRoutingStrategy } from '../types'
import type { StrategyWeightDraft } from './routing-strategy-weights'

export const STRATEGY_LIMIT_FIELDS = [
  ['Minimum multiplier', 'minMultiplier', ''],
  ['Maximum multiplier', 'maxMultiplier', ''],
  ['Minimum cache hit rate', 'minDailyCacheHitRate', '%'],
  ['Maximum TTFT in latest test', 'maxRecentTestTTFTMs', 'ms'],
] as const

export type StrategyDraft = StrategyWeightDraft & {
  id: string
  name: string
} & Record<(typeof STRATEGY_LIMIT_FIELDS)[number][1], string>

export function strategyDraftsFromConfiguration(
  configuration: PricingGroupCatalog
): StrategyDraft[] {
  return Object.entries(configuration.strategies).map(([id, strategy]) => ({
    id,
    name: strategy.name,
    minMultiplier: String(strategy.min_price_multiplier ?? ''),
    maxMultiplier: String(strategy.max_price_multiplier ?? ''),
    minDailyCacheHitRate: String(strategy.min_daily_cache_hit_rate ?? ''),
    maxRecentTestTTFTMs: String(strategy.max_recent_test_ttft_ms ?? ''),
    priceWeight: String(strategy.price_weight),
    availabilityWeight: String(strategy.availability_weight),
    loadWeight: String(strategy.load_weight),
    ttftWeight: String(strategy.ttft_weight),
    recentTestTTFTWeight: String(strategy.recent_test_ttft_weight),
    iqTestConfidenceWeight: String(strategy.iq_test_confidence_weight),
    dailyCacheHitRateWeight: String(strategy.daily_cache_hit_rate_weight),
  }))
}

export function serializeStrategy(
  strategy: StrategyDraft
): PricingGroupRoutingStrategy {
  return {
    name: strategy.name,
    min_price_multiplier:
      strategy.minMultiplier === '' ? null : Number(strategy.minMultiplier),
    max_price_multiplier:
      strategy.maxMultiplier === '' ? null : Number(strategy.maxMultiplier),
    min_daily_cache_hit_rate:
      strategy.minDailyCacheHitRate === ''
        ? null
        : Number(strategy.minDailyCacheHitRate),
    max_recent_test_ttft_ms:
      strategy.maxRecentTestTTFTMs === ''
        ? null
        : Number(strategy.maxRecentTestTTFTMs),
    price_weight: Number(strategy.priceWeight),
    availability_weight: Number(strategy.availabilityWeight),
    load_weight: Number(strategy.loadWeight),
    ttft_weight: Number(strategy.ttftWeight),
    recent_test_ttft_weight: Number(strategy.recentTestTTFTWeight),
    iq_test_confidence_weight: Number(strategy.iqTestConfidenceWeight),
    daily_cache_hit_rate_weight: Number(strategy.dailyCacheHitRateWeight),
  }
}
