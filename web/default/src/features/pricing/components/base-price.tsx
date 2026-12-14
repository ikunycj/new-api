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
import { useTranslation } from 'react-i18next'

import { formatBillingPriceUnit } from '../lib/billing-expr'
import {
  getBasePricingTier,
  getDynamicPriceEntries,
  isDynamicPricingModel,
} from '../lib/dynamic-price'
import { isTokenBasedModel } from '../lib/model-helpers'
import {
  formatOfficialPrice,
  formatOfficialRequestPrice,
  formatPrice,
  formatRequestPrice,
} from '../lib/price'
import type { PricingDisplayModel, TokenUnit } from '../types'
import { PriceValueComparison } from './price-value-comparison'

type BasePriceValues = {
  input?: string
  output?: string
  fixed?: string
}

type BasePriceProps = {
  model: PricingDisplayModel
  tokenUnit: TokenUnit
  showRechargePrice: boolean
  priceRate: number
  usdExchangeRate: number
  showTokenUnit?: boolean
  group?: PricingDisplayModel['display_groups'][number]
}

export function BasePrice(props: BasePriceProps) {
  const { t } = useTranslation()
  const {
    model,
    tokenUnit,
    showRechargePrice,
    priceRate,
    usdExchangeRate,
    showTokenUnit = true,
    group,
  } = props
  const groupName = group?.group ?? model.display_group
  let current: BasePriceValues = {}
  let official: BasePriceValues = {}
  let imageCount: boolean | undefined
  let limit: string | undefined

  if (isDynamicPricingModel(model)) {
    const tier = getBasePricingTier(model)
    if (tier) {
      const formatTierPrice = (
        groupRatioMultiplier: number
      ): BasePriceValues => {
        const entries = getDynamicPriceEntries(tier, {
          tokenUnit,
          showRechargePrice,
          usdExchangeRate,
          groupRatioMultiplier,
        })
        if (tier.billingUnit === 'request') {
          return { fixed: entries[0]?.formatted }
        }
        return {
          input: entries.find((entry) => entry.field === 'inputPrice')
            ?.formatted,
          output: entries.find((entry) => entry.field === 'outputPrice')
            ?.formatted,
        }
      }
      current = formatTierPrice(group?.ratio ?? model.display_group_ratio)
      if (!group) official = formatTierPrice(1)
      imageCount = tier.imageCount
      const bound = tier.conditions.find((condition) => condition.var === 'len')
      if (bound) {
        const size =
          bound.value % 1000 === 0 ? `${bound.value / 1000}K` : bound.value
        limit = `${bound.op === '<=' ? '≤' : '<'}${size}`
      }
    }
  } else if (isTokenBasedModel(model)) {
    for (const type of ['input', 'output'] as const) {
      current[type] = formatPrice(
        model,
        type,
        tokenUnit,
        showRechargePrice,
        priceRate,
        usdExchangeRate,
        groupName
      )
      if (!group) {
        official[type] = formatOfficialPrice(
          model,
          type,
          tokenUnit,
          usdExchangeRate,
          showRechargePrice
        )
      }
    }
  } else {
    current.fixed = formatRequestPrice(
      model,
      showRechargePrice,
      priceRate,
      usdExchangeRate,
      groupName
    )
    if (!group) {
      official.fixed = formatOfficialRequestPrice(
        model,
        usdExchangeRate,
        showRechargePrice
      )
    }
  }

  if (!current.fixed && !current.input && !current.output) {
    return (
      <span className='text-muted-foreground text-xs!'>
        {t('View details')}
      </span>
    )
  }
  if (group) {
    const price =
      current.fixed ?? `${current.input ?? '–'} / ${current.output ?? '–'}`
    return (
      <span className='text-muted-foreground truncate text-right' title={price}>
        {price}
      </span>
    )
  }
  const unit = current.fixed
    ? `/ ${formatBillingPriceUnit('request', imageCount, t)}`
    : showTokenUnit && formatBillingPriceUnit('token', false, t, tokenUnit)
  return (
    <div className='flex flex-wrap items-center gap-x-2 gap-y-0.5'>
      <div className={showTokenUnit ? 'w-full' : undefined}>
        {current.fixed ? (
          <PriceValueComparison
            label={t('Price:')}
            current={current.fixed}
            official={official.fixed}
          />
        ) : (
          <>
            <PriceValueComparison
              label={t('Input:')}
              current={current.input}
              official={official.input}
            />
            <PriceValueComparison
              label={t('Output:')}
              current={current.output}
              official={official.output}
            />
          </>
        )}
      </div>
      {(unit || limit) && (
        <span className='text-muted-foreground text-xs!'>
          {unit}
          {unit && limit && ' · '}
          {limit}
        </span>
      )}
    </div>
  )
}
