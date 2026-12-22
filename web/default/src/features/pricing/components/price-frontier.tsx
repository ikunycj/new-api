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
import { ChevronRight, Focus, Info } from 'lucide-react'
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

import { DEFAULT_TOKEN_UNIT } from '../constants'
import { convertUSDForDisplay, formatPricingCurrency } from '../lib/price'
import {
  buildPriceFrontier,
  getFrontierIcon,
  PRICE_WEIGHTS,
  type FrontierPoint,
} from '../lib/price-frontier'
import type { PricingDisplayModel } from '../types'
import { BasePrice } from './base-price'
import { FrontierPlot } from './frontier-plot'
import { SegmentedControl } from './pricing-toolbar'

type PriceFrontierProps = {
  models: PricingDisplayModel[]
  groups: string[]
  kind: ModelLeaderboardKind
  priceRate: number
  showInCny: boolean
  usdExchangeRate: number
  onModelClick: (name: string) => void
}

function ModelName({ model }: { model: PricingDisplayModel }) {
  const icon = getFrontierIcon(model)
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
  priceRate,
  showInCny,
  usdExchangeRate,
  onModelClick,
}: PriceFrontierProps) {
  const { t } = useTranslation()
  const compact = useMediaQuery('(max-width: 1023px)')
  const [focused, setFocused] = useState(true)
  const [prices, setPrices] = useState<'site' | 'official' | 'both'>('both')
  const [hovered, setHovered] = useState<FrontierPoint>()
  const [pinned, setPinned] = useState<FrontierPoint[]>([])
  const { points, frontier, rows, included } = useMemo(() => {
    // Each price series has its own frontier; only the plot scales are shared.
    const points: FrontierPoint[] = []
    if (prices !== 'official') {
      points.push(...buildPriceFrontier(models, kind, groups, false).points)
    }
    if (prices !== 'site') {
      points.push(...buildPriceFrontier(models, kind, groups, true).points)
    }
    const pointByModel = new Map<PricingDisplayModel, FrontierPoint>()
    for (const point of points) {
      for (const model of point.models) {
        const current = pointByModel.get(model)
        if (!current || (point.onFrontier && !current.onFrontier)) {
          pointByModel.set(model, point)
        }
      }
    }
    const rows = models.map((model) => ({
      model,
      score: model.leaderboard_score ?? 0,
      point: pointByModel.get(model),
    }))
    const frontier = points.filter((point) => point.onFrontier)
    return { points, frontier, rows, included: pointByModel.size }
  }, [models, kind, groups, prices])
  const visiblePoints = focused ? frontier : points
  const excluded = models.length - included
  const selection = pinned.filter((point) => visiblePoints.includes(point))
  const selected =
    (hovered && visiblePoints.includes(hovered) ? hovered : selection[0]) ??
    (compact ? visiblePoints[0] : undefined)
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
  const priceFactor = convertUSDForDisplay(1, showInCny, usdExchangeRate)
  const formatPrice = (value: number) =>
    formatPricingCurrency(value * priceFactor, showInCny)
  const boardCount = `${board} · ${t('{{count}} models', { count: included })}`
  const omitted = excluded > 0 && (
    <p
      role='status'
      className='text-muted-foreground flex items-start gap-1.5 pt-2 text-xs'
    >
      <Info className='mt-0.5 size-3.5 shrink-0' aria-hidden />
      {t(
        '{{count}} models omitted from the chart due to zero scores or missing token prices.',
        {
          count: excluded,
        }
      )}
    </p>
  )
  const priceHeading = (
    <span className='text-muted-foreground inline-flex flex-wrap items-baseline gap-x-1.5 text-xs'>
      {t('Price')}
      <span className='text-muted-foreground/80 font-normal'>
        {t('Our price')}/{t('Official list price')}
      </span>
    </span>
  )
  const rowLayout =
    'col-span-full grid grid-cols-subgrid items-center gap-y-1 px-1.5 text-left text-xs'
  return (
    <section
      aria-label={t('Price-performance frontier')}
      className='grid min-w-0 grid-cols-1 border-t lg:min-h-80 lg:grow lg:grid-cols-[minmax(0,1fr)_minmax(26rem,42%)]'
    >
      <div className='min-w-0 py-3 lg:flex lg:flex-col lg:pt-5 lg:pr-7 lg:pb-0'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div className='flex flex-wrap items-center gap-1.5'>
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
              <TooltipContent className='max-w-72'>
                {t(
                  'The line shows the highest score available at each budget within your filters.'
                )}
                <span className='mt-1 block'>
                  {board} · {formula}
                </span>
              </TooltipContent>
            </Tooltip>
            <span className='text-muted-foreground ml-1 hidden text-xs sm:inline'>
              {boardCount}
            </span>
          </div>
          <SegmentedControl
            ariaLabel={`${t('Price-performance frontier')} · ${t('View mode')}`}
            value={focused ? 'frontier' : 'full'}
            options={[
              { value: 'frontier', icon: Focus, label: t('Focus on frontier') },
              { value: 'full', label: t('Full chart') },
            ]}
            onChange={(value) => setFocused(value === 'frontier')}
          />
        </div>
        <div className='mt-2 flex flex-wrap items-center justify-between gap-2 text-xs lg:mt-3'>
          <span className='text-muted-foreground'>
            <span className='sm:hidden'>{boardCount} · </span>
            {t('Score')} ↑
          </span>
          <div
            role='group'
            aria-label={t('Price')}
            className='flex flex-wrap items-center gap-x-3 gap-y-1'
          >
            {(['site', 'official'] as const).map((source) => {
              const official = source === 'official'
              const checked = prices === 'both' || prices === source
              return (
                <label
                  key={source}
                  className={cn(
                    'inline-flex min-h-8 items-center gap-1.5 rounded-md px-1 text-xs font-medium has-focus-visible:ring-2 has-focus-visible:ring-ring',
                    !checked && 'text-muted-foreground line-through',
                    prices !== source && 'cursor-pointer'
                  )}
                >
                  <input
                    type='checkbox'
                    checked={checked}
                    className={cn(
                      'size-3.5 cursor-[inherit]',
                      official ? 'accent-blue-600' : 'accent-primary'
                    )}
                    aria-disabled={prices === source}
                    onChange={() => {
                      if (prices === source) return
                      if (!checked) setPrices('both')
                      else setPrices(official ? 'site' : 'official')
                    }}
                  />
                  <svg
                    aria-hidden
                    width='22'
                    height='14'
                    className={
                      official
                        ? 'text-blue-600 dark:text-blue-400'
                        : 'text-primary'
                    }
                  >
                    <path
                      d='M0 7H22'
                      stroke='currentColor'
                      strokeWidth='1.75'
                      strokeDasharray={official ? '4 2' : undefined}
                    />
                    <circle
                      cx='11'
                      cy='7'
                      r='4'
                      stroke='currentColor'
                      strokeWidth='1.5'
                      strokeDasharray={official ? '3 2' : undefined}
                      fill='var(--background)'
                    />
                  </svg>
                  {official ? t('Official list price') : t('Our price')}
                </label>
              )
            })}
            {!focused && points.length > frontier.length && (
              <span className='text-muted-foreground inline-flex items-center gap-1.5'>
                <span
                  aria-hidden
                  className='bg-muted-foreground size-2 rounded-full'
                />
                {t('Other models')}
              </span>
            )}
          </div>
        </div>
        {visiblePoints.length > 0 && (
          <>
            <FrontierPlot
              points={visiblePoints}
              focused={focused}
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
            {summaries.length > 0 && (
              <div aria-live='polite' className='mt-2 space-y-1'>
                {summaries.map(({ model, point }) => (
                  <button
                    key={`${point.official}-${model.model_name}`}
                    type='button'
                    className='text-primary bg-primary/10 flex min-h-10 w-full items-center gap-1.5 rounded-md px-2 text-xs font-semibold'
                    onClick={() => onModelClick(model.model_name)}
                  >
                    <ModelName model={model} />
                    <span className='ml-auto shrink-0 tabular-nums'>
                      {point.official
                        ? t('Official list price')
                        : t('Our price')}{' '}
                      {formatPrice(point.price)} · {point.score.toFixed(1)}
                    </span>
                    <ChevronRight aria-hidden className='size-3.5 shrink-0' />
                  </button>
                ))}
              </div>
            )}
          </>
        )}
        {omitted}
      </div>
      {rows.length > 0 && (
        <aside className='min-w-0 border-t pt-3 lg:flex lg:min-h-0 lg:flex-col lg:border-t-0 lg:border-l lg:pt-5 lg:pl-5'>
          <header className='mb-2 flex min-h-8 flex-wrap items-center justify-between gap-1 text-xs'>
            <h3 className='flex items-center gap-2 text-sm font-semibold lg:text-base'>
              {board}
              <span className='text-muted-foreground text-xs font-normal'>
                {rows.length}
              </span>
            </h3>
            <span className='sm:hidden'>{priceHeading}</span>
          </header>
          <div
            key={kind}
            className='grid [scrollbar-width:thin] grid-cols-[minmax(0,1fr)_max-content_0.875rem] gap-x-3 sm:grid-cols-[minmax(0,1fr)_max-content_fit-content(52%)_0.875rem] lg:h-0 lg:grow lg:content-start lg:overflow-y-auto'
          >
            <div
              className={cn(
                rowLayout,
                'bg-background text-muted-foreground sticky top-0 z-10 min-h-8 border-b font-medium'
              )}
            >
              <span className='text-left'>{t('Model')}</span>
              <span className='text-right'>{t('Score')}</span>
              <span className='hidden sm:block'>{priceHeading}</span>
            </div>
            {rows.map(({ model, score, point }) => (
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
                  'hover:bg-muted/60 focus-visible:ring-ring w-full cursor-pointer border-b py-2 font-medium tabular-nums focus-visible:ring-2 focus-visible:ring-inset',
                  selected?.models.includes(model) &&
                    'bg-primary/10 hover:bg-primary/10 text-primary rounded-md border-transparent'
                )}
              >
                <ModelName model={model} />
                <span className='text-right font-semibold'>
                  {score.toFixed(1)}
                </span>
                <div className='col-span-full row-start-2 min-w-0 font-normal sm:col-auto sm:row-auto'>
                  <BasePrice
                    model={model}
                    showTokenUnit={false}
                    tokenUnit={DEFAULT_TOKEN_UNIT}
                    showRechargePrice={showInCny}
                    priceRate={priceRate}
                    usdExchangeRate={usdExchangeRate}
                  />
                </div>
                <ChevronRight className='size-3.5 opacity-70' aria-hidden />
              </button>
            ))}
          </div>
        </aside>
      )}
    </section>
  )
}
