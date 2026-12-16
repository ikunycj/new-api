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
import { ChevronRight, Info } from 'lucide-react'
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
  PRICE_WEIGHTS,
  type FrontierPoint,
} from '../lib/price-frontier'
import type { PricingDisplayModel } from '../types'
import { BasePrice } from './base-price'
import { FrontierPlot } from './frontier-plot'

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
  priceRate,
  showInCny,
  usdExchangeRate,
  onModelClick,
}: PriceFrontierProps) {
  const { t } = useTranslation()
  const compact = useMediaQuery('(max-width: 1023px)')
  const [prices, setPrices] = useState<'site' | 'official' | 'both'>('both')
  const [hovered, setHovered] = useState<FrontierPoint>()
  const [pinned, setPinned] = useState<FrontierPoint[]>([])
  const { points, rows, included } = useMemo(() => {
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
        if (!pointByModel.has(model)) pointByModel.set(model, point)
      }
    }
    const rows = models.flatMap((model) => {
      const score = model.leaderboard_score
      if (score == null) return []
      return [{ model, score, point: pointByModel.get(model) }]
    })
    return { points, rows, included: pointByModel.size }
  }, [models, kind, groups, prices])
  const excluded = models.length - included
  const selection = pinned.filter((point) => points.includes(point))
  const selected =
    (hovered && points.includes(hovered) ? hovered : selection[0]) ??
    (compact ? points[0] : undefined)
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
      {t('{{count}} models omitted: missing score or token price.', {
        count: excluded,
      })}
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
              <TooltipContent className='max-w-72'>
                {t(
                  'The line shows the highest score available at each budget within your filters.'
                )}
                <span className='mt-1 block'>
                  {board} · {formula}
                </span>
              </TooltipContent>
            </Tooltip>
            <span className='text-muted-foreground ml-1 hidden text-xs lg:inline'>
              {boardCount}
            </span>
          </div>
          <div
            role='group'
            aria-label={t('Price')}
            className='flex flex-wrap items-center gap-2'
          >
            {(['site', 'official'] as const).map((source) => {
              const official = source === 'official'
              const checked = prices === 'both' || prices === source
              return (
                <label
                  key={source}
                  className={cn(
                    'inline-flex h-8 items-center gap-1.5 rounded-md border px-2 text-xs font-medium has-focus-visible:ring-2 has-focus-visible:ring-ring',
                    checked
                      ? 'border-primary/40 bg-primary/5'
                      : 'text-muted-foreground hover:bg-muted',
                    prices !== source && 'cursor-pointer'
                  )}
                >
                  <input
                    type='checkbox'
                    checked={checked}
                    className='accent-primary size-3.5 cursor-[inherit]'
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
                    className={official ? 'text-orange-500' : 'text-primary'}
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
                      fill={official ? 'var(--background)' : 'currentColor'}
                    />
                  </svg>
                  {official ? t('Official list price') : t('Our price')}
                </label>
              )
            })}
          </div>
        </div>
        {points.length > 0 && (
          <>
            <div className='text-muted-foreground mt-3 flex flex-wrap items-center justify-between gap-2 text-xs lg:mt-5'>
              <span>
                {compact ? boardCount : board} · {t('Score')}
              </span>
              <div className='flex items-center gap-4'>
                <span className='inline-flex items-center gap-1.5'>
                  <span
                    aria-hidden
                    className={cn(
                      'flex w-5 items-center justify-center border-t-2',
                      prices === 'official'
                        ? 'border-dashed border-orange-500'
                        : 'border-primary'
                    )}
                  >
                    <span
                      className={cn(
                        '-my-1 size-2 rounded-full',
                        prices === 'official'
                          ? 'border border-dashed border-orange-500 bg-background'
                          : 'bg-primary'
                      )}
                    />
                  </span>
                  {t('Frontier models')}
                </span>
                <span className='inline-flex items-center gap-1.5'>
                  <span
                    aria-hidden
                    className={cn(
                      'size-2 rounded-full border',
                      prices === 'official'
                        ? 'border-dashed border-orange-500'
                        : 'border-muted-foreground'
                    )}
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
            <div className='text-muted-foreground py-1 text-center text-xs'>
              {t('Weighted price')}/{DEFAULT_TOKEN_UNIT} {t('tokens')}
            </div>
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
