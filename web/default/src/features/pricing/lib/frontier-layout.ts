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
type Marker = Position & { cx: number; cy: number; paired?: FrontierPoint }

export const FRONTIER_DOT_SIZE = 10

// Keep quote coordinates intact even when the visual markers move.
export function layoutFrontierMarkers(
  positions: Position[],
  area: Bounds,
  diameter: number
) {
  const radius = diameter / 2
  const markers: Marker[] = positions.map((p) => ({ ...p, cx: p.x, cy: p.y }))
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
  // Pair the closest overlapping dots first so an exact match wins in a cluster.
  const officialDots = markers.filter(
    ({ point }) => !point.onFrontier && point.official
  )
  const overlaps = []
  for (const site of markers) {
    if (site.point.onFrontier || site.point.official) continue
    for (const official of officialDots) {
      const distance = Math.hypot(site.x - official.x, site.y - official.y)
      if (distance < FRONTIER_DOT_SIZE) {
        overlaps.push({ site, official, distance })
      }
    }
  }
  overlaps.sort((a, b) => a.distance - b.distance)
  for (const { site, official } of overlaps) {
    if (site.paired || official.paired) continue
    site.paired = official.point
    official.paired = site.point
    site.cx = official.cx = (site.x + official.x) / 2
    site.cy = official.cy = (site.y + official.y) / 2
  }

  return markers
}

function intersects(a: Bounds, b: Bounds) {
  return (
    a.x < b.x + b.width &&
    a.x + a.width > b.x &&
    a.y < b.y + b.height &&
    a.y + a.height > b.y
  )
}

export function layoutFrontierLabels(
  markers: Marker[],
  area: Bounds,
  diameter: number,
  formatPrice?: (price: number) => string
) {
  const right = area.x + area.width
  const bottom = area.y + area.height
  const steps = markers.filter(({ point }) => point.onFrontier)
  const occupied: (Bounds & { point?: FrontierPoint })[] = markers.map(
    ({ cx, cy, point }) => {
      const gap = (point.onFrontier ? diameter : FRONTIER_DOT_SIZE) / 2 + 3
      return {
        x: cx - gap,
        y: cy - gap,
        width: gap * 2,
        height: gap * 2,
        point,
      }
    }
  )
  // Keep text away from both segments of a step, but allow an arrow to cross it.
  const lines: Bounds[] = []
  for (const [i, step] of steps.entries()) {
    const prior = steps[i - 1]
    if (!prior || prior.point.official !== step.point.official) continue
    lines.push(
      { x: prior.x, y: prior.y - 2, width: step.x - prior.x, height: 4 },
      { x: step.x - 2, y: step.y, width: 4, height: prior.y - step.y }
    )
  }
  function placeLabel({ cx, cy, point }: Marker) {
    const name = point.models[0].model_name
    const price = formatPrice?.(point.price)
    const title =
      point.models.length === 1 ? name : `${name} +${point.models.length - 1}`
    const width = Math.min(
      Math.max(
        title.length * (area.width < 420 ? 5.4 : 6),
        (price?.length ?? 0) * 7.5
      ) + 6,
      166,
      area.width
    )
    const height = price ? 32 : 16
    const center = Math.max(area.x, Math.min(cx - width / 2, right - width))
    const columns = [center]
    for (let shift = 12; shift <= 72; shift += 12) {
      columns.push(center - shift, center + shift)
    }
    // Start close to the logo, then try successive rows in crowded areas.
    for (let gap = diameter / 2 + 12; gap <= 120; gap += 8) {
      const before = cx - gap - width
      const after = cx + gap
      const above = cy - gap - height
      const below = cy + gap
      const upper = columns.map((left) => [left, above])
      const lower = columns.map((left) => [left, below])
      const choices = point.official
        ? [[after, cy - 8], ...lower, ...upper, [before, cy - 8]]
        : [[before, cy - 8], ...upper, ...lower, [after, cy - 8]]
      for (const x of [before, after]) {
        choices.push([x, cy - 8 - gap], [x, cy - 8 + gap])
      }
      for (const [left, top] of choices) {
        if (
          left < area.x ||
          top < 0 ||
          left + width > right ||
          top + height > bottom
        ) {
          continue
        }
        const box = { x: left, y: top, width, height }
        const overlaps = (b: Bounds) => intersects(b, box)
        if (occupied.some(overlaps) || lines.some(overlaps)) continue

        // Aim at the name's nearest edge, with the price on the far side.
        const side = left === before || left === after
        const alignRight = side && left < cx
        let x2 = Math.max(left + 16, Math.min(cx, left + width - 16))
        let y2 = top === above ? top + height + 1 : top - 1
        if (side) {
          x2 = alignRight ? left + width : left
          y2 = top + 8
        }
        const dx = x2 - cx
        const dy = y2 - cy
        const length = Math.hypot(dx, dy)
        const offset = (diameter / 2 + 2) / length
        const arrow = { x1: cx + dx * offset, y1: cy + dy * offset, x2, y2 }
        // Keep the arrow clear of dots, names and earlier arrows.
        const shaft: Bounds[] = []
        for (let d = diameter / 2 + 5; d < length; d += 4) {
          shaft.push({
            x: cx + (dx * d) / length - 2,
            y: cy + (dy * d) / length - 2,
            width: 4,
            height: 4,
          })
        }
        if (
          shaft.some((part) =>
            occupied.some((b) => b.point !== point && intersects(b, part))
          )
        ) {
          continue
        }
        occupied.push(
          { x: left, y: top - 1, width, height: height + 2 },
          ...shaft
        )
        return [
          {
            point,
            price,
            title,
            left,
            top,
            width,
            above: top === above,
            side,
            alignRight,
            arrow,
          },
        ]
      }
    }
    return []
  }

  // On narrow plots, place the central names before the outer labels can crowd them out.
  const middle = (area.x + right) / 2
  steps.sort((a, b) =>
    area.width < 420
      ? Math.abs(a.cx - middle) - Math.abs(b.cx - middle)
      : a.cy - b.cy
  )
  const labels = steps.flatMap(placeLabel)
  if (labels.length === steps.length) return labels

  // A nearby name can occupy the only free spot for a more crowded logo.
  const placed = new Set(labels.map(({ point }) => point))
  steps.sort(
    (a, b) => Number(placed.has(a.point)) - Number(placed.has(b.point))
  )
  occupied.length = markers.length
  const alternative = steps.flatMap(placeLabel)
  return alternative.length > labels.length ? alternative : labels
}
