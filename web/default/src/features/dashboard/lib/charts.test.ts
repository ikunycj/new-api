import assert from 'node:assert/strict'
import { describe, test } from 'node:test'

import { formatChartTime } from '@/lib/time'

import { processChartData, processUserChartData } from './charts'

const hour = 3_600
const start = Date.UTC(2026, 11, 30, 12) / 1_000
const point = {
  created_at: start,
  model_name: 'alpha',
  token_used: 120,
  count: 36,
}

describe('published console chart intervals', () => {
  test('keeps a single visible point for one complete hour', () => {
    const charts = processChartData(
      [point],
      'hour',
      undefined,
      undefined,
      'tokens',
      {
        revision: 7,
        start_timestamp: start,
        end_timestamp: start + hour - 1,
      }
    )
    const time = formatChartTime(start, 'hour')
    assert.deepEqual(charts.spec_area.data[0].values, [
      { Time: time, Model: 'alpha', rawQuota: 120, Usage: 120, TimeSum: 120 },
    ])
    assert.equal(charts.spec_area.point.visible, true)
    assert.equal(charts.spec_model_line.point.visible, true)
    assert.deepEqual(
      charts.spec_model_line.data[0].values.map(
        ({ Time }: { Time: string }) => Time
      ),
      [time, time]
    )
  })

  test('preserves distant observations across New Year and bounds padding to the published range', () => {
    const last = start + 10 * 24 * hour
    const data = [{ ...point, created_at: last, token_used: 80 }, point]
    for (const granularity of ['hour', 'day'] as const) {
      const charts = processChartData(
        data,
        granularity,
        undefined,
        undefined,
        'tokens',
        {
          revision: 7,
          start_timestamp: start,
          end_timestamp: last + hour - 1,
        }
      )
      const allowed = new Set<string>()
      for (let timestamp = start; timestamp <= last; timestamp += hour) {
        allowed.add(formatChartTime(timestamp, granularity))
      }
      const values: { Time: string; Usage: number }[] =
        charts.spec_area.data[0].values
      assert.ok(values.every(({ Time }) => allowed.has(Time)))
      assert.deepEqual(
        values
          .filter(({ Usage }) => Usage > 0)
          .map(({ Time, Usage }) => [Time, Usage]),
        [
          [formatChartTime(start, granularity), 120],
          [formatChartTime(last, granularity), 80],
        ]
      )
      const throughput: { Time: string; Metric: string; Value: number }[] =
        charts.spec_model_line.data[0].values
      assert.deepEqual(
        throughput
          .filter(({ Metric, Value }) => Metric === 'QPS' && Value > 0)
          .map(({ Time }) => Time),
        [
          formatChartTime(start, granularity),
          formatChartTime(last, granularity),
        ]
      )
    }
  })

  test('pads users only within the published hours and keeps unscoped trends unpadded', () => {
    const data = [{ ...point, username: 'a', quota: 200 }]
    const charts = processUserChartData(data, 'hour', undefined, 10, 'quota', {
      revision: 7,
      start_timestamp: start,
      end_timestamp: start + 2 * hour - 1,
    })
    const trend: { Time: string; rawQuota: number }[] =
      charts.spec_user_trend.data[0].values
    assert.deepEqual(
      trend.map(({ Time, rawQuota }) => [Time, rawQuota]),
      [
        [formatChartTime(start, 'hour'), 200],
        [formatChartTime(start + hour, 'hour'), 0],
      ]
    )
    const dashboard = processUserChartData(data, 'hour')
    assert.equal(dashboard.spec_user_trend.data[0].values.length, 1)
  })

  test('keeps users with identical display names separate', () => {
    const data = [1, 2].map((user_id) => ({
      ...point,
      username: 'same',
      user_id,
      quota: 100,
    }))
    const chart = processUserChartData(data, 'hour')
    const trend: { User: string }[] = chart.spec_user_trend.data[0].values
    assert.deepEqual(trend.map((row) => row.User).sort(), [
      'same #1',
      'same #2',
    ])
  })

  test('leaves an empty result empty', () => {
    const charts = processChartData(
      [],
      'hour',
      undefined,
      undefined,
      'tokens',
      {
        revision: 7,
        start_timestamp: start,
        end_timestamp: start + hour - 1,
      }
    )
    assert.deepEqual(charts.spec_area.data[0].values, [])
    assert.deepEqual(charts.spec_model_line.data[0].values, [])
  })

  test('keeps the default seven-point timeline for callers without a published range', () => {
    const charts = processChartData(
      [point],
      'hour',
      undefined,
      undefined,
      'tokens'
    )
    const values: { Time: string; Usage: number }[] =
      charts.spec_area.data[0].values
    assert.deepEqual(
      values.map(({ Time }) => Time),
      Array.from({ length: 7 }, (_, index) =>
        formatChartTime(start - (6 - index) * hour, 'hour')
      ).sort()
    )
    assert.equal(
      values.reduce((total, value) => total + value.Usage, 0),
      120
    )
  })
})
