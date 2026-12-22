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
import { ticks as d3Ticks } from 'd3-array'

import type { FrontierPoint } from './price-frontier'

export function frontierPriceAxis(prices: number[], compact: boolean) {
  const min = Math.min(...prices)
  const max = Math.max(...prices)
  // Free quotes must remain visible. A linear axis also suits a narrow price range.
  if (min === 0 || max / min < 10) {
    const limit = max > 0 ? max * 1.08 : 1
    return {
      scale: 'linear' as const,
      domain: [0, limit],
      ticks: d3Ticks(0, limit, compact ? 4 : 6),
    }
  }
  const low = min / 1.35
  const high = max * 1.35
  const ticks: number[] = []
  for (
    let power = Math.floor(Math.log10(low));
    power <= Math.log10(high);
    power++
  ) {
    for (const factor of [1, 2, 5]) {
      const tick = factor * 10 ** power
      if (tick >= low && tick <= high) ticks.push(tick)
    }
  }
  return { scale: 'log' as const, domain: [low, high], ticks }
}

type Position = { x: number; y: number; point: FrontierPoint }
type Bounds = { x: number; y: number; width: number; height: number }

// Only move the badges. The line and the end of each leader stay at the quote.
export function layoutFrontierMarkers(
  positions: Position[],
  area: Bounds,
  diameter: number
) {
  const radius = diameter / 2
  const markers = positions.map((p) => ({ ...p, cx: p.x, cy: p.y }))
  const placed: typeof markers = []
  const right = area.x + area.width
  const bottom = area.y + area.height
  for (const marker of markers) {
    if (!marker.point.onFrontier) continue
    const fits = (x: number, y: number) =>
      x >= area.x + radius &&
      x <= right - radius &&
      y >= radius &&
      y <= bottom - radius &&
      placed.every((m) => Math.hypot(m.cx - x, m.cy - y) >= diameter + 5) &&
      positions.every(
        (p) =>
          p.point === marker.point ||
          (p.x === marker.x && p.y === marker.y && p.point.onFrontier) ||
          Math.hypot(p.x - x, p.y - y) >= radius + 7
      )

    if (!fits(marker.x, marker.y)) {
      // Prefer a short vertical leader so that the marker still reads at the same price.
      search: for (
        let offset = radius + 9;
        offset <= diameter * 3;
        offset += 5
      ) {
        for (const angle of [-90, 90, -45, 45, -135, 135, 0, 180]) {
          const radians = (angle * Math.PI) / 180
          const x = marker.x + offset * Math.cos(radians)
          const y = marker.y + offset * Math.sin(radians)
          if (!fits(x, y)) continue
          marker.cx = x
          marker.cy = y
          break search
        }
      }
    }
    placed.push(marker)
  }
  return markers
}

type Marker = Position & { cx: number; cy: number }

export function layoutFrontierLabels(
  steps: Marker[],
  area: Bounds,
  diameter: number,
  formatPrice: (price: number) => string
) {
  const gap = diameter / 2 + 5
  const right = area.x + area.width
  const bottom = area.y + area.height
  const occupied = steps.map(({ cx, cy }) => ({
    x: cx - gap,
    y: cy - gap,
    width: 2 * gap,
    height: 2 * gap,
  }))
  // Reserve both parts of each step, including where the two series cross.
  for (const [i, step] of steps.entries()) {
    const prior = steps[i - 1]
    if (!prior || prior.point.official !== step.point.official) continue
    occupied.push(
      { x: prior.x, y: prior.y - 2, width: step.x - prior.x, height: 4 },
      { x: step.x - 2, y: step.y, width: 4, height: prior.y - step.y }
    )
  }
  const labeled = new Set<string>()
  return steps.flatMap(({ cx, cy, point }) => {
    const name = point.models[0].model_name
    const price = formatPrice(point.price)
    const text =
      point.models.length === 1 ? name : `${name} +${point.models.length - 1}`
    // Repeated models only need their second price. Prefer a price alone in tight spaces.
    for (const withName of labeled.has(name) ? [false] : [true, false]) {
      const width = Math.min(
        withName ? text.length * 7.3 + 10 : price.length * 7.5 + 6,
        166,
        area.width
      )
      const height = withName ? 34 : 18
      const center = Math.max(area.x, Math.min(cx - width / 2, right - width))
      const above = [center, cy - gap - height]
      const below = [center, cy + gap]
      const before = [cx - gap - width, cy - height / 2 - 4]
      const upperLeft = [cx - gap - width, cy - height - 6]
      const after = [cx + gap, cy - height / 2 + 6]
      const lowerRight = [cx + 5, cy + gap]
      const choices = point.official
        ? [lowerRight, below, after, above, before]
        : [before, upperLeft, above, below, after]
      for (const [left, top] of choices) {
        if (
          left < area.x ||
          top < 0 ||
          left + width > right ||
          top + height > bottom
        ) {
          continue
        }
        if (
          occupied.some(
            (b) =>
              b.x < left + width &&
              b.x + b.width > left &&
              b.y < top + height &&
              b.y + b.height > top
          )
        ) {
          continue
        }
        occupied.push({ x: left, y: top, width, height })
        if (withName) labeled.add(name)
        return [
          {
            point,
            price,
            title: withName ? text : undefined,
            left,
            top,
            width,
            alignRight: left === before[0],
          },
        ]
      }
    }
    return []
  })
}
