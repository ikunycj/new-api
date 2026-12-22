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
import type { ModelLeaderboardKind } from '@/hooks/use-model-leaderboards'

import type { PricingDisplayModel } from '../types'
import { getBasePricingTier, isDynamicPricingModel } from './dynamic-price'
import { isTokenBasedModel } from './model-helpers'
import { calculateTokenPrice } from './price'

// AIHOT's five usage profiles, expressed as percentages of total tokens.
export const PRICE_WEIGHTS = {
  overall: { cache: 70, input: 20, output: 10 },
  coding: { cache: 97, input: 2, output: 1 },
  reasoning: { cache: 0, input: 25, output: 75 },
  professional: { cache: 70, input: 20, output: 10 },
  knowledge: { cache: 0, input: 75, output: 25 },
} satisfies Record<
  ModelLeaderboardKind,
  { cache: number; input: number; output: number }
>

export type FrontierPoint = {
  models: PricingDisplayModel[]
  price: number
  score: number
  onFrontier: boolean
  official: boolean
  previous?: { price: number; score: number }
}

// These ranked model IDs have no vendor metadata in the catalog. Keep the
// substitution visual only, without changing which vendor filters apply.
export function getFrontierIcon(model: PricingDisplayModel) {
  const icon = model.vendor_icon || model.icon
  if (icon) return icon
  const name = model.model_name.toLowerCase()
  if (name === 'hy4') return 'Hunyuan.Color'
  if (name === 'mimo-v2.6-pro') return 'XiaomiMiMo'
}

function weightedTokenPrice(
  model: PricingDisplayModel,
  kind: ModelLeaderboardKind
) {
  const weights = PRICE_WEIGHTS[kind]
  let input, output, cache
  if (isDynamicPricingModel(model)) {
    const tier = getBasePricingTier(model)
    if (tier?.billingUnit !== 'token' || tier.imageCount) return
    input = tier.inputPrice
    output = tier.outputPrice
    cache = tier.cacheReadPrice
  } else {
    if (!isTokenBasedModel(model)) return
    input = calculateTokenPrice(model, 'input', 1)
    output = calculateTokenPrice(model, 'output', 1)
    cache = calculateTokenPrice(model, 'cache', 1)
  }
  if (input == null || output == null || input < 0 || output < 0) return
  let weighted = input * weights.input + output * weights.output
  if (weights.cache) {
    if (cache == null || cache < 0) return
    weighted += cache * weights.cache
  }
  return weighted / 100
}

export function buildPriceFrontier(
  models: PricingDisplayModel[],
  kind: ModelLeaderboardKind,
  groups: readonly string[],
  official: boolean
) {
  const candidates = models.flatMap((model) => {
    const score = model.leaderboard_score ?? 0
    if (!Number.isFinite(score) || score === 0) return []
    const base = weightedTokenPrice(model, kind)
    if (base == null) return []
    // display_groups is sorted by rate. Never use a cheaper group outside the filter.
    const ratio = groups.length
      ? model.display_groups.find(({ group }) => groups.includes(group))?.ratio
      : model.display_group_ratio
    if (ratio == null) return []
    // Discard arithmetic noise without rounding to the displayed currency precision.
    const price = Number((official ? base : base * ratio).toPrecision(15))
    if (!Number.isFinite(price) || price < 0) return []
    return [{ model, price, score }]
  })
  candidates.sort((a, b) => a.price - b.price || b.score - a.score)

  const points: FrontierPoint[] = []
  const frontier: FrontierPoint[] = []
  for (const { model, price, score } of candidates) {
    const last = points.at(-1)
    if (last?.price === price && last.score === score) {
      last.models.push(model)
      continue
    }
    // The highest score at each price comes first. Equal scores at higher prices are dominated.
    const best = frontier.at(-1)
    const onFrontier = !best || score > best.score
    const point = {
      models: [model],
      price,
      score,
      onFrontier,
      official,
      previous: best && { price: best.price, score: best.score },
    }
    points.push(point)
    if (onFrontier) frontier.push(point)
  }
  return {
    points,
    frontier,
    included: candidates.length,
    excluded: models.length - candidates.length,
  }
}
