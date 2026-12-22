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
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import {
  CartesianGrid,
  ComposedChart,
  ResponsiveContainer,
  XAxis,
  YAxis,
  usePlotArea,
  useXAxisScale,
  useYAxisScale,
} from 'recharts'

import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { DEFAULT_TOKEN_UNIT } from '../constants'
import {
  frontierPriceAxis,
  layoutFrontierLabels,
  layoutFrontierMarkers,
} from '../lib/frontier-layout'
import { getFrontierIcon, type FrontierPoint } from '../lib/price-frontier'

type PlotProps = {
  points: FrontierPoint[]
  focused: boolean
  selected?: FrontierPoint
  compact: boolean
  priceFactor: number
  formatPrice: (price: number) => string
  onHover: (point?: FrontierPoint) => void
  onSelect: (points: FrontierPoint[]) => void
}

function FrontierLogo({ point, size }: { point: FrontierPoint; size: number }) {
  const model = point.models[0]
  const icon = getFrontierIcon(model)
  return (
    <span
      aria-hidden
      className='flex items-center justify-center text-xs font-semibold'
    >
      {icon
        ? getLobeIcon(icon, size)
        : (model.vendor_name || model.model_name).charAt(0).toUpperCase()}
    </span>
  )
}

function FrontierLayer({
  points,
  focused,
  selected,
  compact,
  priceFactor,
  formatPrice,
  onHover,
  onSelect,
}: PlotProps) {
  const { t } = useTranslation()
  const area = usePlotArea()
  const xScale = useXAxisScale()
  const yScale = useYAxisScale()
  const diameter = compact ? 26 : 32
  const positions = useMemo(() => {
    if (!area || !xScale || !yScale) return []
    const anchors = points.flatMap((point) => {
      const x = xScale(point.price * priceFactor)
      const y = yScale(point.score)
      return x == null || y == null ? [] : [{ x, y, point }]
    })
    return layoutFrontierMarkers(anchors, area, diameter)
  }, [points, priceFactor, area, xScale, yScale, diameter])
  if (!area) return null

  // A displaced badge always selects its own model. Only ordinary dots share hit areas.
  function atPointer(
    event: React.MouseEvent<HTMLButtonElement>,
    target: (typeof positions)[number]
  ) {
    if (
      target.point.onFrontier ||
      (event.type === 'click' && event.detail === 0)
    ) {
      return [target.point]
    }
    const bounds = event.currentTarget.getBoundingClientRect()
    const px = target.x + event.clientX - bounds.left - bounds.width / 2
    const py = target.y + event.clientY - bounds.top - bounds.height / 2
    const distance = (p: typeof target) => Math.hypot(p.x - px, p.y - py)
    return positions
      .filter((p) => p === target || (!p.point.onFrontier && distance(p) <= 14))
      .sort((a, b) => distance(a) - distance(b))
      .map((p) => p.point)
  }
  const bottom = area.y + area.height
  const steps = positions.filter(({ point }) => point.onFrontier)
  const active = positions.find(({ point }) => point === selected)
  // Equal prices can land on the same pixel, with different preceding steps.
  const tooltipPoints =
    !compact && selected
      ? points.filter(
          (p) => p.price === selected.price && p.score === selected.score
        )
      : []
  const labels = focused
    ? layoutFrontierLabels(steps, area, diameter, formatPrice)
    : []
  return (
    <>
      {[false, true].map((official) => {
        const path = steps
          .filter(({ point }) => point.official === official)
          .map(({ x, y }, index) => (index ? `H${x}V${y}` : `M${x},${y}`))
          .join('')
        if (!path) return null
        return (
          <path
            key={official ? 'official' : 'site'}
            d={path}
            className={
              official
                ? 'stroke-blue-600 dark:stroke-blue-400'
                : 'stroke-primary'
            }
            strokeDasharray={official ? '6 4' : undefined}
            strokeWidth={official ? 2 : 1.75}
            fill='none'
          />
        )
      })}
      {steps.map(({ x, y, cx, cy, point }) =>
        x === cx && y === cy ? null : (
          <g
            key={String(point.official) + point.models[0].model_name}
            className={
              point.official
                ? 'text-blue-600 dark:text-blue-400'
                : 'text-primary'
            }
          >
            <line
              x1={x}
              y1={y}
              x2={cx}
              y2={cy}
              stroke='currentColor'
              strokeWidth={1.5}
              strokeDasharray='2 2'
            />
            <circle cx={x} cy={y} r={2.5} fill='currentColor' />
          </g>
        )
      )}
      {active && (
        <line
          x1={active.x}
          x2={active.x}
          y1={active.y}
          y2={bottom}
          className={
            active.point.official
              ? 'stroke-blue-600 dark:stroke-blue-400'
              : 'stroke-primary'
          }
          strokeDasharray='3 4'
          opacity={0.55}
        />
      )}
      <foreignObject width='100%' height='100%' overflow='visible'>
        <div className='relative size-full'>
          {positions.map((position) => {
            const { point, cx, cy } = position
            const isActive = point === selected
            const names = point.models.map((m) => m.model_name).join(', ')
            return (
              <button
                key={`${point.official}-${point.models[0].model_name}`}
                type='button'
                aria-label={`${names} · ${point.official ? t('Official list price') : t('Our price')} · ${formatPrice(point.price)} · ${t(
                  'Score'
                )} ${point.score.toFixed(1)}`}
                aria-pressed={isActive}
                style={{
                  left: cx,
                  top: cy,
                  width: point.onFrontier ? diameter : 20,
                  height: point.onFrontier ? diameter : 20,
                }}
                className={cn(
                  'focus-visible:ring-ring absolute flex -translate-x-1/2 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full focus-visible:z-20 focus-visible:ring-2 focus-visible:outline-none',
                  point.onFrontier &&
                    'bg-background ring-background z-10 border-2 ring-2',
                  point.onFrontier &&
                    (point.official
                      ? 'border-dashed border-blue-600 dark:border-blue-400'
                      : 'border-primary'),
                  isActive && 'z-20 ring-4',
                  isActive &&
                    (point.official ? 'ring-blue-500/25' : 'ring-primary/25')
                )}
                onMouseMove={(event) => {
                  if (!compact) onHover(atPointer(event, position)[0])
                }}
                onMouseLeave={() => {
                  if (!compact) onHover()
                }}
                onFocus={() => onHover(point)}
                onBlur={() => onHover()}
                onClick={(event) => {
                  const nearby = atPointer(event, position)
                  onHover(undefined)
                  onSelect(compact ? nearby : nearby.slice(0, 1))
                }}
              >
                {point.onFrontier ? (
                  <FrontierLogo point={point} size={compact ? 16 : 20} />
                ) : (
                  <span
                    aria-hidden
                    className={cn(
                      'size-2 rounded-full',
                      point.official
                        ? 'bg-background border-muted-foreground size-2.5 border-[1.5px]'
                        : 'bg-muted-foreground',
                      isActive && 'bg-foreground'
                    )}
                  />
                )}
              </button>
            )
          })}
          {labels.map(
            ({ point, price, title, left, top, width, alignRight }) => (
              <span
                key={String(point.official) + point.models[0].model_name}
                style={{ left, top, width }}
                className={cn(
                  'bg-background/95 pointer-events-none absolute rounded px-0.5 text-center text-xs leading-4 font-medium tabular-nums',
                  alignRight && 'text-right'
                )}
              >
                {title && <span className='block truncate'>{title}</span>}
                <span
                  className={cn(
                    'font-semibold',
                    point.official
                      ? 'text-blue-700 dark:text-blue-300'
                      : 'text-primary'
                  )}
                >
                  {price}
                </span>
              </span>
            )
          )}
          {!compact && active && (
            <div
              className='bg-foreground text-background pointer-events-none absolute z-30 w-max max-w-56 -translate-y-1/2 rounded-md px-3 py-2 text-xs tabular-nums shadow-sm'
              style={{
                top: Math.max(36, active.cy),
                ...(active.cx > area.x + area.width / 2
                  ? { right: `calc(100% - ${active.cx - 22}px)` }
                  : { left: active.cx + 22 }),
              }}
            >
              {tooltipPoints.map(
                ({ models, official, price, score, previous }, index) => (
                  <div
                    key={official ? 'official' : 'site'}
                    className='not-first:mt-2'
                  >
                    {(index === 0 ||
                      models.length !== tooltipPoints[0].models.length ||
                      models.some(
                        (model, i) => model !== tooltipPoints[0].models[i]
                      )) && (
                      <div className='mb-0.5 font-medium wrap-anywhere'>
                        {models.map((m) => m.model_name).join(', ')}
                      </div>
                    )}
                    <strong>
                      {official ? t('Official list price') : t('Our price')}{' '}
                      {formatPrice(price)} · {t('Score')} {score.toFixed(1)}
                    </strong>
                    {previous && (
                      <div className='mt-1'>
                        {t('vs. previous frontier')}: +
                        {formatPrice(price - previous.price)} ·{' '}
                        {score > previous.score ? '+' : ''}
                        {(score - previous.score).toFixed(1)}
                      </div>
                    )}
                  </div>
                )
              )}
            </div>
          )}
        </div>
      </foreignObject>
    </>
  )
}

export function FrontierPlot(props: PlotProps) {
  const { t } = useTranslation()
  const { compact, points, priceFactor } = props
  const tick = { fill: 'var(--muted-foreground)', fontSize: compact ? 10 : 12 }
  const priceAxis = frontierPriceAxis(
    points.map((p) => p.price * priceFactor),
    compact
  )
  const scores = points.map((p) => p.score)
  const min = Math.min(...scores)
  const max = Math.max(...scores)
  const step = max - min > (compact ? 22 : 32) ? 10 : 5
  const low = Math.max(0, Math.floor((min - 1) / step) * step)
  const high = Math.ceil((max + 1) / step) * step
  const ticks = Array.from(
    { length: 1 + (high - low) / step },
    (_, i) => low + i * step
  )
  return (
    <>
      <div className='h-[clamp(18rem,39dvh,23rem)] w-full min-w-0 lg:h-72 lg:grow'>
        <ResponsiveContainer width='100%' height='100%'>
          <ComposedChart
            data={points}
            margin={{ left: 0, right: 16, top: 32, bottom: 0 }}
            accessibilityLayer={false}
          >
            <CartesianGrid
              vertical={false}
              stroke='var(--border)'
              strokeDasharray='3 4'
            />
            <XAxis
              type='number'
              dataKey={(point: FrontierPoint) => point.price * priceFactor}
              {...priceAxis}
              niceTicks='none'
              tick={tick}
              tickLine={false}
              axisLine={{ stroke: 'var(--border)' }}
              tickFormatter={(value: number) =>
                String(Number(value.toPrecision(6)))
              }
            />
            <YAxis
              type='number'
              dataKey='score'
              width={compact ? 28 : 36}
              domain={[low, high]}
              padding={{ bottom: low === 0 ? 12 : 0 }}
              tick={tick}
              tickLine={false}
              axisLine={false}
              ticks={ticks}
            />
            <FrontierLayer {...props} />
          </ComposedChart>
        </ResponsiveContainer>
      </div>
      <div className='text-muted-foreground py-1 text-center text-xs'>
        {t('Weighted price')}/{DEFAULT_TOKEN_UNIT} {t('tokens')}
        {priceAxis.scale === 'log' && <> · {t('Log scale')}</>}
      </div>
    </>
  )
}
