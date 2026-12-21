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
import { useQuery } from '@tanstack/react-query'
import { type UseFormReturn, useWatch } from 'react-hook-form'

import { Button } from '@/components/ui/button'
import { ComboboxInput } from '@/components/ui/combobox-input'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from '@/components/ui/input-group'
import { Switch } from '@/components/ui/switch'
import { getEnabledModels } from '@/features/channels/api'
import { getPricingGroupModels } from '@/features/system-settings/api'

import {
  applyMonitorAvailabilityBoost,
  formatMonitorAvailability,
} from '../lib/format'
import type {
  ChannelMonitorFormInput,
  ChannelMonitorFormValues,
} from '../lib/schema'
import type { ChannelMonitor } from '../types'
import { MonitorHistoryBars, MonitorStatusBadge } from './monitor-status'

const monitorFields = [
  {
    name: 'interval_seconds',
    label: '测试间隔',
    min: 1,
    max: 86400,
    unit: '秒',
    step: 1,
  },
  {
    name: 'timeout_seconds',
    label: '请求超时',
    min: 1,
    max: 120,
    unit: '秒',
    step: 1,
  },
  {
    name: 'availability_boost_percent',
    label: '可用率加成',
    min: 0,
    max: 100,
    unit: '%',
    step: 0.01,
  },
] as const

export function ChannelMonitorFormCard({
  form,
  monitor,
  group,
  allowlist,
}: {
  form: UseFormReturn<
    ChannelMonitorFormInput,
    unknown,
    ChannelMonitorFormValues
  >
  monitor: ChannelMonitor | null
  group: string | null
  allowlist: string[] | null
}) {
  const models = useQuery({
    queryKey:
      group === null
        ? ['monitor-enabled-models']
        : ['pricing-group-models', group],
    queryFn: async () => {
      if (group !== null) return getPricingGroupModels(group)
      const result = await getEnabledModels()
      if (!result.success) throw new Error(result.message || '模型列表加载失败')
      return [...(result.data ?? [])].sort()
    },
  })
  const options = (models.data ?? [])
    .filter((name) => !allowlist || allowlist.includes(name))
    .map((name) => ({ label: name, value: name }))
  const boost = Number(
    useWatch({ control: form.control, name: 'availability_boost_percent' })
  )
  const enabled = useWatch({ control: form.control, name: 'enabled' })
  return (
    <Form {...form}>
      <section aria-label='监控功能' className='space-y-4'>
        <div className='flex items-center justify-between gap-3'>
          <h3 className='text-sm font-semibold'>监控功能</h3>
          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <FormItem className='flex items-center gap-2 space-y-0'>
                <FormLabel className='text-xs'>启用定时测试</FormLabel>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        </div>
        <FormField
          control={form.control}
          name='test_model'
          render={({ field }) => (
            <FormItem>
              <div className='flex items-center justify-between gap-2'>
                <FormLabel htmlFor='monitor-model'>测试模型</FormLabel>
                {models.isSuccess && (
                  <span className='text-muted-foreground text-xs'>
                    {options.length} 个可选模型
                  </span>
                )}
              </div>
              <ComboboxInput
                id='monitor-model'
                options={options}
                value={field.value}
                onValueChange={field.onChange}
                allowCustomValue
                placeholder='搜索或输入模型名称'
                emptyText='未找到匹配模型'
              />
              <FormMessage />
              {models.isLoading && (
                <p className='text-muted-foreground text-xs' role='status'>
                  模型加载中…
                </p>
              )}
              {models.isError && (
                <div
                  role='alert'
                  className='text-destructive flex items-center gap-2 text-xs'
                >
                  模型列表加载失败
                  <Button
                    type='button'
                    variant='outline'
                    size='xs'
                    onClick={() => void models.refetch()}
                  >
                    重试
                  </Button>
                </div>
              )}
              {models.isSuccess && !options.length && (
                <p className='text-muted-foreground text-xs'>
                  {group === null ? '暂无已启用的模型' : '当前分组暂无可选模型'}
                </p>
              )}
              {enabled &&
                field.value.trim() &&
                allowlist &&
                !allowlist.includes(field.value.trim()) && (
                  <p className='text-destructive text-xs' role='alert'>
                    当前测试模型不在分组白名单内。
                  </p>
                )}
            </FormItem>
          )}
        />
        <div className='grid grid-cols-2 gap-3 min-[420px]:grid-cols-3'>
          {monitorFields.map(({ name, label, min, max, step, unit }) => (
            <FormField
              key={name}
              control={form.control}
              name={name}
              render={({ field }) => (
                <FormItem className='min-w-0 content-start'>
                  <FormLabel>{label}</FormLabel>
                  <InputGroup>
                    <FormControl>
                      <InputGroupInput
                        type='number'
                        className='px-2 tabular-nums'
                        min={min}
                        max={max}
                        step={step}
                        ref={field.ref}
                        onBlur={field.onBlur}
                        value={String(field.value ?? '')}
                        onChange={(event) =>
                          field.onChange(
                            event.target.value === ''
                              ? ''
                              : event.target.valueAsNumber
                          )
                        }
                      />
                    </FormControl>
                    <InputGroupAddon align='inline-end' className='pr-2'>
                      <InputGroupText>{unit}</InputGroupText>
                    </InputGroupAddon>
                  </InputGroup>
                  <FormMessage />
                </FormItem>
              )}
            />
          ))}
        </div>
        {monitor && (
          <div className='space-y-3 border-t pt-3 text-xs'>
            <div className='flex items-center gap-2'>
              <span className='font-medium'>最近测试</span>
              <MonitorStatusBadge status={monitor.status} />
              <span className='text-muted-foreground ml-auto tabular-nums'>
                {monitor.latest_latency_ms == null
                  ? '暂无延迟数据'
                  : `${monitor.latest_latency_ms} ms`}
              </span>
            </div>
            <MonitorHistoryBars
              results={monitor.recent_results}
              size='compact'
            />
            <div className='flex flex-wrap justify-between gap-2 tabular-nums'>
              {(
                [
                  ['7 天', monitor.raw_availability_7d],
                  ['30 天', monitor.raw_availability_30d],
                ] as const
              ).map(([period, raw]) => (
                <div key={period} className='flex items-center gap-1.5'>
                  <span className='text-muted-foreground'>{period}可用率</span>
                  {boost > 0 && boost <= 100 && raw !== null && (
                    <span className='text-muted-foreground'>
                      {formatMonitorAvailability(raw)} →
                    </span>
                  )}
                  <strong className='font-medium'>
                    {formatMonitorAvailability(
                      applyMonitorAvailabilityBoost(
                        raw,
                        boost >= 0 && boost <= 100 ? boost : 0
                      )
                    )}
                  </strong>
                </div>
              ))}
            </div>
          </div>
        )}
      </section>
    </Form>
  )
}
