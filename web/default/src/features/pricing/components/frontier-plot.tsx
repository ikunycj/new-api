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
import { ArrowRight } from 'lucide-react'
import { useId, useMemo } from 'react'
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
  FRONTIER_DOT_SIZE,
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

export function FrontierDot(props: {
  cx: number
  cy: number
  official: boolean
  radius?: number
}) {
  return (
    <circle
      cx={props.cx}
      cy={props.cy}
      r={props.radius ?? FRONTIER_DOT_SIZE / 2 - 1}
      fill='var(--background)'
      stroke='currentColor'
      strokeWidth={2}
      pathLength={24}
      strokeDasharray={props.official ? '2.5 1.5' : undefined}
      strokeDashoffset={props.official ? 1.25 : undefined}
    />
  )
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
  const arrowId = useId()
  const area = usePlotArea()
  const xScale = useXAxisScale()
  const yScale = useYAxisScale()
  const diameter = compact ? 20 : 22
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
      return target.paired ? [target.point, target.paired] : [target.point]
    }
    const bounds = event.currentTarget.getBoundingClientRect()
    const px = target.cx + event.clientX - bounds.left - bounds.width / 2
    const py = target.cy + event.clientY - bounds.top - bounds.height / 2
    const distance = (p: typeof target) => Math.hypot(p.cx - px, p.cy - py)
    const nearby = positions
      .filter((p) => p === target || (!p.point.onFrontier && distance(p) <= 14))
      .sort((a, b) => distance(a) - distance(b))
    const closest = nearby[0]
    if (closest.paired) {
      return closest.point.official === px >= closest.cx
        ? [closest.point, closest.paired]
        : [closest.paired, closest.point]
    }
    return nearby.map((p) => p.point)
  }
  const bottom = area.y + area.height
  const steps = positions.filter(({ point }) => point.onFrontier)
  const active = positions.find(({ point }) => point === selected)
  // A split ring can represent two slightly different prices or scores.
  const tooltipPoints =
    !compact && selected
      ? points.filter((p) => {
          if (active?.paired) return p === selected || p === active.paired
          return p.price === selected.price && p.score === selected.score
        })
      : []
  const labels = layoutFrontierLabels(
    positions,
    area,
    diameter,
    focused ? formatPrice : undefined
  )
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
            <FrontierDot cx={x} cy={y} radius={3} official={point.official} />
          </g>
        )
      )}
      <defs>
        <marker
          id={arrowId}
          markerWidth={7}
          markerHeight={8}
          refX={6}
          refY={4}
          orient='auto'
        >
          <path
            d='M1 1L6 4L1 7'
            fill='none'
            stroke='currentColor'
            className='text-neutral-400'
          />
        </marker>
      </defs>
      <g aria-hidden className='pointer-events-none stroke-neutral-400'>
        {labels.map(({ point, arrow }) => (
          <line
            key={String(point.official) + point.models[0].model_name}
            {...arrow}
            markerEnd={`url(#${arrowId})`}
          />
        ))}
      </g>
      <foreignObject width='100%' height='100%' overflow='visible'>
        <div className='relative size-full'>
          {positions.map((position) => {
            const { point, cx, cy, paired } = position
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
                    'bg-background ring-background z-10 border-[1.5px] ring-1 after:absolute after:size-[26px] after:rounded-full lg:after:size-8',
                  point.onFrontier &&
                    (point.official
                      ? 'border-dashed border-blue-600 dark:border-blue-400'
                      : 'border-primary'),
                  paired &&
                    (point.official
                      ? '[clip-path:inset(-4px_-4px_-4px_50%)]'
                      : '[clip-path:inset(-4px_50%_-4px_-4px)]'),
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
                  <FrontierLogo point={point} size={compact ? 12 : 13} />
                ) : (
                  <svg
                    aria-hidden
                    width={FRONTIER_DOT_SIZE}
                    height={FRONTIER_DOT_SIZE}
                    className={
                      point.official
                        ? 'text-blue-600 dark:text-blue-400'
                        : 'text-primary'
                    }
                  >
                    <FrontierDot
                      cx={FRONTIER_DOT_SIZE / 2}
                      cy={FRONTIER_DOT_SIZE / 2}
                      official={point.official}
                    />
                  </svg>
                )}
              </button>
            )
          })}
          {labels.map(
            ({
              point,
              price,
              title,
              left,
              top,
              width,
              above,
              side,
              alignRight,
            }) => (
              <span
                key={String(point.official) + point.models[0].model_name}
                style={{ left, top, width }}
                className={cn(
                  'bg-background/95 pointer-events-none absolute flex flex-col rounded px-0.5 text-center text-[11px] leading-4 font-medium tabular-nums lg:text-xs lg:leading-4',
                  above && 'flex-col-reverse',
                  side && 'text-left',
                  alignRight && 'text-right'
                )}
              >
                <span className='truncate'>{title}</span>
                {price && (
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
                )}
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

export function FrontierPlot(props: PlotProps & { currency: string }) {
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
      <div className='h-[clamp(21rem,45dvh,26rem)] w-full min-w-0 lg:h-80 lg:grow'>
        <ResponsiveContainer width='100%' height='100%'>
          <ComposedChart
            data={points}
            margin={{
              left: 0,
              right: 16,
              top: props.focused ? 44 : 88,
              bottom: 0,
            }}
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
      <div className='flex flex-wrap items-center justify-center gap-x-2 py-1 text-xs'>
        <span className='text-foreground inline-flex items-center gap-0.5 text-sm font-semibold'>
          {t('Price')}
          <ArrowRight aria-hidden className='size-4' />
        </span>
        <span className='text-muted-foreground'>
          {props.currency} / 1{DEFAULT_TOKEN_UNIT} {t('tokens')}
          {priceAxis.scale === 'log' && <> · {t('Log scale')}</>}
        </span>
      </div>
    </>
  )
}
