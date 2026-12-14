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

import { cn } from '@/lib/utils'

import type { FrontierPoint } from '../lib/price-frontier'

type PlotProps = {
  points: FrontierPoint[]
  selected?: FrontierPoint
  compact: boolean
  priceFactor: number
  formatPrice: (price: number) => string
  onHover: (point?: FrontierPoint) => void
  onSelect: (points: FrontierPoint[]) => void
}

function FrontierLayer({
  points,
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
  if (!area || !xScale || !yScale) return null

  const positions = points.flatMap((point) => {
    const x = xScale(point.price * priceFactor)
    const y = yScale(point.score)
    return x == null || y == null ? [] : [{ x, y, point }]
  })
  // Hit boxes overlap in dense clusters. Resolve the nearest actual coordinate.
  function atPointer(
    event: React.MouseEvent<HTMLButtonElement>,
    target: (typeof positions)[number]
  ) {
    if (event.type === 'click' && event.detail === 0) return [target.point]
    const bounds = event.currentTarget.getBoundingClientRect()
    const px = target.x + event.clientX - bounds.left - bounds.width / 2
    const py = target.y + event.clientY - bounds.top - bounds.height / 2
    const distance = (p: typeof target) => Math.hypot(p.x - px, p.y - py)
    return positions
      .filter((p) => p === target || distance(p) <= 14)
      .sort((a, b) => distance(a) - distance(b))
      .map((p) => p.point)
  }
  const right = area.x + area.width
  const bottom = area.y + area.height
  const steps = positions.filter(({ point }) => point.onFrontier)
  const path = steps
    .map(({ x, y }, index) => (index ? `H${x}V${y}` : `M${x},${y}`))
    .join('')
  const active = positions.find(({ point }) => point === selected)
  const previous = selected?.previous
  const boxes: { left: number; right: number; y: number }[] = []
  // Give the selected label first choice of space. Hide crowded labels, not data points.
  const labels = (
    active ? [active, ...steps.filter((p) => p !== active)] : steps
  ).flatMap(({ x, y, point }) => {
    if (compact && point !== selected) return []
    const name = point.models[0].model_name
    const text =
      point.models.length === 1 ? name : `${name} +${point.models.length - 1}`
    const width = Math.min(text.length * 7.5 + 16, 162, area.width)
    const left = Math.max(area.x, Math.min(x - width / 2, right - width))
    const top = [y - 28, y + 11, y - 48, y + 30].find(
      (candidate) =>
        candidate >= 0 &&
        candidate + 17 < bottom &&
        !boxes.some(
          (b) =>
            Math.abs(candidate - b.y) < 20 &&
            b.left < left + width &&
            b.right > left
        ) &&
        !positions.some(
          (p) =>
            Math.abs(p.y - candidate - 8) < 14 &&
            p.x > left - 6 &&
            p.x < left + width + 6
        )
    )
    if (top == null) return []
    boxes.push({ left, right: left + width, y: top })
    return [
      <span
        key={name}
        style={{ left, top, width }}
        className={cn(
          'pointer-events-none absolute truncate text-center text-xs font-semibold [text-shadow:0_0_4px_var(--background),0_0_3px_var(--background)]',
          point === selected ? 'text-primary' : 'text-foreground'
        )}
      >
        {text}
      </span>,
    ]
  })

  return (
    <>
      {path && (
        <path
          d={`${path}H${right}`}
          stroke='var(--primary)'
          strokeWidth={1.75}
          fill='none'
        />
      )}
      {active && (
        <line
          x1={active.x}
          x2={active.x}
          y1={active.y}
          y2={bottom}
          stroke='var(--primary)'
          strokeDasharray='3 4'
          opacity={0.55}
        />
      )}
      <foreignObject width='100%' height='100%' overflow='visible'>
        <div className='relative size-full'>
          {positions.map((position) => {
            const { point, x, y } = position
            const isActive = point === selected
            const names = point.models.map((m) => m.model_name).join(', ')
            return (
              <button
                key={point.models[0].model_name}
                type='button'
                aria-label={`${names} · ${formatPrice(point.price)} · ${t(
                  'Score'
                )} ${point.score.toFixed(1)}`}
                aria-pressed={isActive}
                style={{ left: x, top: y }}
                className={cn(
                  'focus-visible:ring-ring absolute flex size-5 -translate-x-1/2 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full focus-visible:ring-2 focus-visible:outline-none',
                  point.onFrontier && 'z-10',
                  isActive && 'z-20'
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
                <span
                  className={cn(
                    'bg-background border-muted-foreground size-2 rounded-full border-[1.5px]',
                    point.onFrontier && 'bg-primary border-background size-3',
                    isActive &&
                      'ring-primary/25 border-background size-3.5 ring-4',
                    isActive && !point.onFrontier && 'bg-muted-foreground'
                  )}
                />
              </button>
            )
          })}
          {labels}
          {!compact && active && selected && (
            <div
              className='bg-foreground text-background pointer-events-none absolute z-30 w-max max-w-56 -translate-y-1/2 rounded-md px-3 py-2 text-xs tabular-nums shadow-sm'
              style={{
                top: Math.max(36, active.y),
                ...(active.x > area.x + area.width / 2
                  ? { right: `calc(100% - ${active.x - 16}px)` }
                  : { left: active.x + 16 }),
              }}
            >
              <div className='mb-0.5 font-medium wrap-anywhere'>
                {selected.models.map((m) => m.model_name).join(', ')}
              </div>
              <strong>
                {formatPrice(selected.price)} · {t('Score')}{' '}
                {selected.score.toFixed(1)}
              </strong>
              {previous && (
                <div className='mt-1'>
                  {t('vs. previous frontier')}: +
                  {formatPrice(selected.price - previous.price)} ·{' '}
                  {selected.score > previous.score ? '+' : ''}
                  {(selected.score - previous.score).toFixed(1)}
                </div>
              )}
            </div>
          )}
        </div>
      </foreignObject>
    </>
  )
}

export function FrontierPlot(props: PlotProps) {
  const { compact, points, priceFactor } = props
  const tick = { fill: 'var(--muted-foreground)', fontSize: compact ? 10 : 12 }
  const scores = points.map((p) => p.score)
  const min = Math.min(...scores)
  const max = Math.max(...scores)
  const step = max - min > (compact ? 22 : 32) ? 10 : 5
  const low = Math.floor((min - 1) / step) * step
  const high = Math.ceil((max + 1) / step) * step
  const ticks = Array.from(
    { length: 1 + (high - low) / step },
    (_, i) => low + i * step
  )
  return (
    <div className='h-56 w-full min-w-0 lg:h-80'>
      <ResponsiveContainer width='100%' height='100%'>
        <ComposedChart
          data={points}
          margin={{ left: 0, right: 16, top: 26, bottom: 0 }}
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
            domain={[0, points.some((p) => p.price > 0) ? 'auto' : 1]}
            tickCount={compact ? 5 : 7}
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
            tick={tick}
            tickLine={false}
            axisLine={false}
            ticks={ticks}
          />
          <FrontierLayer {...props} />
        </ComposedChart>
      </ResponsiveContainer>
    </div>
  )
}
