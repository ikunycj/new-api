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
import { ArrowUp, ChevronRight, CircleHelp, Info } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { useMediaQuery } from '@/hooks/use-media-query'
import type { ModelLeaderboardKind } from '@/hooks/use-model-leaderboards'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { TOKEN_UNIT_DIVISORS } from '../constants'
import { formatBillingPriceUnit } from '../lib/billing-expr'
import { convertUSDForDisplay, formatPricingCurrency } from '../lib/price'
import {
  buildPriceFrontier,
  PRICE_WEIGHTS,
  type FrontierPoint,
} from '../lib/price-frontier'
import type { PricingDisplayModel, TokenUnit } from '../types'
import { FrontierPlot } from './frontier-plot'
import { SegmentedControl } from './pricing-toolbar'

type PriceFrontierProps = {
  models: PricingDisplayModel[]
  groups: string[]
  kind: ModelLeaderboardKind
  tokenUnit: TokenUnit
  showInCny: boolean
  usdExchangeRate: number
  onModelClick: (name: string) => void
}

function ModelName({ model }: { model: PricingDisplayModel }) {
  const icon = model.icon || model.vendor_icon
  return (
    <span className='flex min-w-0 items-center gap-2 text-left'>
      {icon && <span className='shrink-0'>{getLobeIcon(icon, 16)}</span>}
      <span className='truncate' title={model.model_name}>
        {model.model_name}
      </span>
    </span>
  )
}

export default function PriceFrontier({
  models,
  groups,
  kind,
  tokenUnit,
  showInCny,
  usdExchangeRate,
  onModelClick,
}: PriceFrontierProps) {
  const { t } = useTranslation()
  const compact = useMediaQuery('(max-width: 1023px)')
  const [official, setOfficial] = useState(false)
  const [hovered, setHovered] = useState<FrontierPoint>()
  const [pinned, setPinned] = useState<FrontierPoint[]>([])
  const { points, frontier, included, excluded } = useMemo(
    () => buildPriceFrontier(models, kind, groups, official),
    [models, kind, groups, official]
  )
  const rows = frontier.flatMap((point) =>
    point.models.map((model) => ({ model, point }))
  )
  const selection = pinned.filter((point) => points.includes(point))
  const selected =
    (hovered && points.includes(hovered) ? hovered : selection[0]) ??
    (compact ? frontier[0] : undefined)
  const summaries =
    selected && (compact || selected.models.length > 1)
      ? [selected, ...selection.filter((p) => p !== selected)].flatMap(
          (point) => point.models.map((model) => ({ point, model }))
        )
      : []
  const board = {
    overall: t('Overall ranking'),
    coding: t('Coding ranking'),
    reasoning: t('Research ranking'),
    professional: t('Professional work ranking'),
    knowledge: t('Knowledge Q&A ranking'),
  }[kind]
  const weights = PRICE_WEIGHTS[kind]
  const formula = [
    ...(weights.cache ? [`${t('Cache Read')} × ${weights.cache}%`] : []),
    `${t('Input')} × ${weights.input}%`,
    `${t('Output')} × ${weights.output}%`,
  ].join(' + ')
  const priceFactor =
    convertUSDForDisplay(1, showInCny, usdExchangeRate) /
    TOKEN_UNIT_DIVISORS[tokenUnit]
  const formatPrice = (value: number) =>
    formatPricingCurrency(
      value * priceFactor,
      showInCny,
      4,
      tokenUnit === 'K' ? 9 : 6
    )
  const boardCount = `${board} · ${t('{{count}} models', { count: included })}`
  const omitted = excluded > 0 && (
    <p
      role='status'
      className='text-muted-foreground flex items-start gap-1.5 py-4 text-xs'
    >
      <Info className='mt-0.5 size-3.5 shrink-0' aria-hidden />
      {t('{{count}} models omitted: missing score or token price.', {
        count: excluded,
      })}
    </p>
  )
  const rowLayout =
    'grid grid-cols-[minmax(0,1fr)_minmax(5rem,auto)_3rem_0.875rem] items-center gap-1.5 px-1 text-right text-xs'
  return (
    <section
      aria-label={t('Price-performance frontier')}
      className='grid min-w-0 grid-cols-1 border-t lg:grid-cols-[minmax(0,7fr)_minmax(20rem,3fr)]'
    >
      <div className='min-w-0 py-3 lg:py-5 lg:pr-7'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div className='flex items-center gap-1.5'>
            <h2 className='text-base font-semibold lg:text-lg'>
              {t('Price-performance frontier')}
            </h2>
            <Tooltip>
              <TooltipTrigger
                aria-label={t('Price-performance frontier')}
                className='text-muted-foreground hover:text-foreground inline-flex size-5 items-center justify-center'
              >
                <Info className='size-3.5' />
              </TooltipTrigger>
              <TooltipContent className='max-w-64'>
                {t(
                  'The line shows the highest score available at each budget within your filters.'
                )}
              </TooltipContent>
            </Tooltip>
            <span className='text-muted-foreground ml-1 hidden text-xs lg:inline'>
              {boardCount}
            </span>
          </div>
          <SegmentedControl
            options={[
              { value: 'site', label: t('Our price') },
              { value: 'official', label: t('Official list price') },
            ]}
            value={official ? 'official' : 'site'}
            onChange={(v) => setOfficial(v === 'official')}
            ariaLabel={t('Price')}
          />
        </div>
        {points.length > 0 ? (
          <>
            <div className='text-muted-foreground mt-3 flex flex-wrap items-center justify-between gap-2 text-xs lg:mt-5'>
              <span>
                {board} · {t('Score')}
              </span>
              <div className='flex items-center gap-4'>
                <span className='inline-flex items-center gap-1.5'>
                  <span
                    aria-hidden
                    className='bg-primary flex h-0.5 w-5 items-center justify-center'
                  >
                    <span className='bg-primary size-2 rounded-full' />
                  </span>
                  {t('Frontier models')}
                </span>
                <span className='inline-flex items-center gap-1.5'>
                  <span
                    aria-hidden
                    className='border-muted-foreground size-2 rounded-full border'
                  />
                  {t('Other models')}
                </span>
              </div>
            </div>
            <FrontierPlot
              points={points}
              priceFactor={priceFactor}
              selected={selected}
              compact={compact}
              formatPrice={formatPrice}
              onHover={setHovered}
              onSelect={(nearby) => {
                const [point] = nearby
                if (!compact && point.models.length === 1) {
                  onModelClick(point.models[0].model_name)
                } else {
                  setPinned(nearby)
                }
              }}
            />
            <div className='text-muted-foreground flex items-center justify-center gap-1 text-xs'>
              {t('Weighted price')} ({showInCny ? '¥' : '$'} /{' '}
              {formatBillingPriceUnit('token', false, t, tokenUnit)})
              <Tooltip>
                <TooltipTrigger
                  aria-label={t('Weighted price')}
                  className='hover:text-foreground inline-flex size-6 items-center justify-center'
                >
                  <CircleHelp className='size-3.5' />
                </TooltipTrigger>
                <TooltipContent className='max-w-72'>
                  {board} · {formula}
                </TooltipContent>
              </Tooltip>
            </div>
            {summaries.length > 0 && (
              <div aria-live='polite' className='mt-2 space-y-1'>
                {summaries.map(({ model, point }) => (
                  <button
                    key={model.model_name}
                    type='button'
                    className='text-primary bg-primary/10 flex min-h-10 w-full items-center gap-1.5 rounded-md px-2 text-xs font-semibold'
                    onClick={() => onModelClick(model.model_name)}
                  >
                    <ModelName model={model} />
                    <span className='ml-auto shrink-0 tabular-nums'>
                      {formatPrice(point.price)} · {point.score.toFixed(1)}
                    </span>
                    <ChevronRight aria-hidden className='size-3.5 shrink-0' />
                  </button>
                ))}
              </div>
            )}
          </>
        ) : (
          omitted
        )}
      </div>
      {points.length > 0 && (
        <aside className='min-w-0 border-t pt-3 lg:border-t-0 lg:border-l lg:pt-5 lg:pl-6'>
          <header className='mb-2 flex min-h-8 flex-wrap items-center justify-between gap-1 text-xs'>
            <h3 className='flex items-center gap-2 text-sm font-semibold lg:text-base'>
              {t('Frontier models')}
              <span className='text-muted-foreground text-xs font-normal'>
                {rows.length}
              </span>
            </h3>
            <span className='text-muted-foreground'>
              {compact
                ? boardCount
                : `${official ? t('Official list price') : t('Our price')} · ${
                    board
                  }`}
            </span>
          </header>
          <div className='[scrollbar-width:thin] lg:max-h-80 lg:overflow-y-auto'>
            <div
              className={cn(
                rowLayout,
                'bg-background text-muted-foreground sticky top-0 z-10 min-h-8 border-b font-medium'
              )}
            >
              <span className='text-left'>{t('Model')}</span>
              <span className='inline-flex items-center justify-end'>
                {t('Weighted price')}
                <ArrowUp aria-hidden className='size-3 shrink-0' />
              </span>
              <span>{t('Score')}</span>
            </div>
            {rows.map(({ model, point }) => (
              <button
                key={model.model_name}
                type='button'
                onMouseEnter={() => {
                  if (!compact) setHovered(point)
                }}
                onMouseLeave={() => setHovered(undefined)}
                onFocus={() => setHovered(point)}
                onBlur={() => setHovered(undefined)}
                onClick={() => onModelClick(model.model_name)}
                className={cn(
                  rowLayout,
                  'hover:bg-muted/60 focus-visible:ring-ring min-h-11 w-full cursor-pointer border-b font-semibold tabular-nums focus-visible:ring-2 focus-visible:ring-inset lg:min-h-13',
                  selected === point &&
                    'bg-primary/10 hover:bg-primary/10 text-primary rounded-md border-transparent'
                )}
              >
                <ModelName model={model} />
                <span>{formatPrice(point.price)}</span>
                <span>{point.score.toFixed(1)}</span>
                <ChevronRight className='size-3.5 opacity-70' aria-hidden />
              </button>
            ))}
          </div>
          {omitted}
        </aside>
      )}
    </section>
  )
}
