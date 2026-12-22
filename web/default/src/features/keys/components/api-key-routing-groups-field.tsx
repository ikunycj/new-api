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
import { Link } from '@tanstack/react-router'
import {
  Check,
  ChevronsUpDown,
  CircleDollarSign,
  ExternalLink,
  GripVertical,
  Route,
  Trash2,
  TriangleAlert,
} from 'lucide-react'
import { Reorder, useDragControls } from 'motion/react'
import { useMemo, useState, type ComponentProps, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { GroupTags } from '@/components/group-tags'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { GroupTestButton } from '@/features/channel-monitors/components/group-test-button'
import { MonitorHistoryBars } from '@/features/channel-monitors/components/monitor-status'
import { formatMonitorAvailability } from '@/features/channel-monitors/lib/format'
import type {
  ChannelMonitorResult,
  GroupStatusMonitor,
} from '@/features/channel-monitors/types'
import { getUserModels } from '@/lib/api'
import type { PricingGroupTag } from '@/lib/group-tags'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { MAX_GROUP_CANDIDATES } from '../lib'

export type ApiKeyRoutingGroupOption = {
  value: string
  label: string
  remark?: string
  tags?: PricingGroupTag[]
  groupType?: 'subscription' | 'normal'
  recentResults?: ChannelMonitorResult[]
  monitor?: GroupStatusMonitor
  ratio?: number | string
}

type ApiKeyRoutingGroupsFieldProps = Pick<
  ComponentProps<typeof Button>,
  'id' | 'aria-describedby' | 'aria-invalid' | 'onBlur' | 'ref'
> & {
  disabled?: boolean
  allowMixedGroups: boolean
  modelsByGroup?: Record<string, string[]>
  onValueChange: (value: string[]) => void
  options: ApiKeyRoutingGroupOption[]
  placeholder?: string
  value: string[]
}

function GroupName(props: { name: string; remark?: string }) {
  const name = (
    <span
      className={cn(
        'min-w-0 truncate text-base font-semibold',
        props.remark && 'max-w-[65%] shrink-0'
      )}
    >
      {props.name}
    </span>
  )
  if (!props.remark) return name
  return (
    <Tooltip>
      <TooltipTrigger
        delay={0}
        render={
          <span className='flex max-w-full min-w-0 items-baseline gap-1.5' />
        }
      >
        {name}
        <span className='text-muted-foreground min-w-0 truncate text-xs'>
          {props.remark}
        </span>
      </TooltipTrigger>
      <TooltipContent>
        <p className='max-w-64 wrap-anywhere whitespace-pre-wrap'>
          {props.remark}
        </p>
      </TooltipContent>
    </Tooltip>
  )
}

function GroupRatioBadge(props: { ratio?: number | string }) {
  if (props.ratio === undefined || props.ratio === '') return null

  return (
    <Badge
      variant='secondary'
      className='bg-muted text-foreground/80 shrink-0 px-1.5 tabular-nums'
    >
      {props.ratio}x
    </Badge>
  )
}

function GroupModelList(props: { group: string }) {
  const { t } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const models = useQuery({
    queryKey: ['user-models', userId, props.group],
    queryFn: () => getUserModels(props.group),
  })

  if (models.isPending) return t('Loading...')
  if (models.isError || !models.data.success) return t('Failed to fetch models')
  if (!models.data.data?.length) return t('No models available')

  return (
    <ul className='max-h-48 min-w-0 space-y-0.5 overflow-y-auto overscroll-contain font-mono wrap-anywhere'>
      {models.data.data.map((model) => (
        <li key={model}>{model}</li>
      ))}
    </ul>
  )
}

type RoutingGroupRowProps = {
  disabled?: boolean
  group: string
  index: number
  showTestButton: boolean
  onMove: (index: number, direction: -1 | 1) => void
  onRemove: (group: string) => void
  option?: ApiKeyRoutingGroupOption
  total: number
}

type RoutingGroupCardProps = {
  option: ApiKeyRoutingGroupOption
  showTestButton: boolean
  className?: string
} & (
  | {
      mode: 'search'
      selected: boolean
      disabled?: boolean
      onSelect: () => void
    }
  | { mode: 'selected'; dragHandle: ReactNode; removeButton: ReactNode }
)

function RoutingGroupCard(props: RoutingGroupCardProps) {
  const { t } = useTranslation()
  const option = props.option
  const history = option.recentResults
  const hasDetails = !!history?.length || !!option.tags?.length
  const content = (
    <>
      <div className='col-start-1 row-span-2 row-start-1 grid place-items-center'>
        {props.mode === 'selected' ? (
          props.dragHandle
        ) : (
          <span
            aria-hidden='true'
            className={cn(
              'border-foreground/35 grid size-4 place-items-center rounded-sm border',
              props.selected &&
                'border-primary bg-primary text-primary-foreground'
            )}
          >
            {props.selected && <Check className='size-3' strokeWidth={3} />}
          </span>
        )}
      </div>
      <div
        className={cn(
          'col-start-2 row-start-1 flex min-w-0 items-center',
          !hasDetails && 'row-span-2'
        )}
      >
        {option.groupType === 'subscription' && (
          <Badge variant='outline' className='text-primary mr-1.5 shrink-0'>
            {t('Subscription')}
          </Badge>
        )}
        <GroupName name={option.label} remark={option.remark} />
      </div>
      <div
        className={cn(
          'col-start-3 row-start-1 flex items-center',
          !props.showTestButton && 'row-span-2'
        )}
      >
        <GroupRatioBadge ratio={option.ratio} />
      </div>
      {hasDetails && (
        <div className='col-span-2 col-start-2 row-start-2 flex min-w-0 items-center gap-2'>
          {!!history?.length && (
            <GroupTestHistory
              results={history}
              withTags={!!option.tags?.length}
            />
          )}
          <GroupTags tags={option.tags} className='flex-1' />
        </div>
      )}
    </>
  )
  const contentLayout =
    'row-span-2 grid min-w-0 grid-cols-[1.75rem_minmax(0,1fr)_auto] grid-rows-subgrid items-center gap-x-1.5 gap-y-0.5'
  return (
    <div
      className={cn(
        'border-foreground/25 bg-card has-[[cmdk-item][data-selected=true]]:border-primary/60 has-[[cmdk-item][data-selected=true]]:bg-muted/50 grid min-h-16 grid-cols-[minmax(0,1fr)_auto_1.75rem] gap-x-1 gap-y-0.5 rounded-lg border px-1 py-1.5 motion-safe:transition-colors',
        props.className
      )}
    >
      {props.mode === 'search' ? (
        <CommandItem
          value={option.value}
          data-checked={props.selected}
          disabled={props.disabled}
          onSelect={props.onSelect}
          className={cn(
            contentLayout,
            'cursor-pointer p-0 data-selected:bg-transparent [&>svg:last-child]:hidden'
          )}
        >
          {content}
        </CommandItem>
      ) : (
        <div className={contentLayout}>{content}</div>
      )}
      {props.showTestButton && (
        <div
          className='col-start-2 row-span-2 row-start-1 grid grid-rows-subgrid items-center'
          onKeyDown={(event) => {
            if (
              props.mode === 'search' &&
              (event.key === 'Enter' || event.key === ' ')
            ) {
              event.stopPropagation()
            }
          }}
        >
          <GroupTestButton
            monitor={option.monitor}
            size='xs'
            className='min-w-14 tabular-nums'
            label={t('Test')}
          />
          <Tooltip>
            <TooltipTrigger
              delay={0}
              render={
                <Link
                  to='/pricing'
                  search={{ group: option.value }}
                  target='_blank'
                  rel='noopener noreferrer'
                  className={cn(
                    buttonVariants({ variant: 'ghost', size: 'xs' }),
                    'text-muted-foreground hover:text-primary'
                  )}
                />
              }
            >
              {t('Model')}
              <ExternalLink aria-hidden='true' />
            </TooltipTrigger>
            <TooltipContent>
              <GroupModelList group={option.value} />
            </TooltipContent>
          </Tooltip>
        </div>
      )}
      {props.mode === 'selected' && (
        <div className='col-start-3 row-span-2 row-start-1 self-center'>
          {props.removeButton}
        </div>
      )}
    </div>
  )
}

function RoutingGroupRow(props: RoutingGroupRowProps) {
  const { t } = useTranslation()
  const dragControls = useDragControls()
  const [isDragging, setIsDragging] = useState(false)
  const groupLabel = props.option?.label ?? props.group
  const canReorder = !props.disabled && props.total > 1

  return (
    <Reorder.Item
      as='div'
      value={props.group}
      dragListener={false}
      dragControls={dragControls}
      onDragStart={() => setIsDragging(true)}
      onDragEnd={() => setIsDragging(false)}
      whileDrag={{ zIndex: 20 }}
      className='relative rounded-lg'
    >
      <RoutingGroupCard
        mode='selected'
        option={props.option ?? { value: props.group, label: groupLabel }}
        showTestButton={props.showTestButton && !!props.option}
        className={
          isDragging
            ? 'border-primary ring-primary/25 cursor-grabbing ring-2'
            : undefined
        }
        dragHandle={
          <Tooltip>
            <TooltipTrigger
              render={
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  disabled={!canReorder}
                  className='bg-muted text-foreground/70 hover:bg-primary/10 hover:text-primary h-9 w-7 cursor-grab touch-none rounded-md active:cursor-grabbing disabled:cursor-default [&_svg]:size-5'
                  aria-keyshortcuts='ArrowUp ArrowDown'
                  aria-label={t('Drag to reorder {{group}}', {
                    group: groupLabel,
                  })}
                  onPointerDown={(event) => {
                    if (!canReorder) return
                    if (event.pointerType === 'mouse' && event.button !== 0) {
                      return
                    }
                    dragControls.start(event)
                  }}
                  onKeyDown={(event) => {
                    if (!canReorder) return
                    if (event.key === 'ArrowUp') {
                      event.preventDefault()
                      props.onMove(props.index, -1)
                    } else if (event.key === 'ArrowDown') {
                      event.preventDefault()
                      props.onMove(props.index, 1)
                    }
                  }}
                />
              }
            >
              <GripVertical strokeWidth={3} aria-hidden='true' />
            </TooltipTrigger>
            <TooltipContent>
              {t('Drag to reorder {{group}}', { group: groupLabel })}
            </TooltipContent>
          </Tooltip>
        }
        removeButton={
          <Tooltip>
            <TooltipTrigger
              render={
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  className='text-muted-foreground hover:bg-destructive/10 hover:text-destructive size-7'
                  aria-label={t('Remove {{group}}', { group: groupLabel })}
                  disabled={props.disabled}
                  onClick={() => props.onRemove(props.group)}
                />
              }
            >
              <Trash2 aria-hidden='true' />
            </TooltipTrigger>
            <TooltipContent>{t('Remove')}</TooltipContent>
          </Tooltip>
        }
      />
    </Reorder.Item>
  )
}

function GroupTestHistory(props: {
  results: ChannelMonitorResult[]
  withTags: boolean
}) {
  const { t } = useTranslation()
  const recentResults = props.results.slice(-30)
  const successful = recentResults.filter((result) => result.success).length
  const rate = (successful * 100) / recentResults.length
  return (
    <div
      className={cn(
        'flex min-w-0 items-center gap-1.5 text-xs',
        props.withTags && 'min-w-28 max-w-[calc(100%-6rem)]'
      )}
    >
      <div className='w-40 min-w-0'>
        <MonitorHistoryBars results={recentResults} size='mini' />
      </div>
      <strong
        className='text-foreground shrink-0 font-medium tabular-nums'
        title={t('Success rate over the last 30 tests')}
      >
        <span className='sr-only'>
          {t('Success rate over the last 30 tests')}{' '}
        </span>
        {formatMonitorAvailability(rate)}
      </strong>
    </div>
  )
}

export function ApiKeyRoutingGroupsField(props: ApiKeyRoutingGroupsFieldProps) {
  const { t } = useTranslation()
  const defaultModelOrder = useSystemConfigStore(
    (state) => state.config.defaultModelOrder
  )
  const [open, setOpen] = useState(false)
  const [searchValue, setSearchValue] = useState('')
  const [announcement, setAnnouncement] = useState('')

  const options = useMemo(() => props.options, [props.options])

  const optionByValue = useMemo(
    () => new Map(options.map((option) => [option.value, option])),
    [options]
  )

  const filteredOptions = useMemo(() => {
    const search = searchValue.trim().toLowerCase()
    if (!search) return options

    return options.filter((option) => {
      const searchable = [
        option.value,
        option.label,
        option.remark ?? '',
        String(option.ratio ?? ''),
      ]
        .join(' ')
        .toLowerCase()
      return searchable.includes(search)
    })
  }, [options, searchValue])

  const conflicts = useMemo(() => {
    if (!props.modelsByGroup) return []

    const modelGroups = new Map<string, string[]>()
    for (const group of props.value) {
      for (const model of props.modelsByGroup[group] ?? []) {
        const groups = modelGroups.get(model) ?? []
        groups.push(group)
        modelGroups.set(model, groups)
      }
    }
    const defaultRanks = new Map(
      defaultModelOrder.map((model, index) => [model, index])
    )
    return [...modelGroups.entries()]
      .filter(([, groups]) => groups.length > 1)
      .sort(
        ([leftModel], [rightModel]) =>
          (defaultRanks.get(leftModel) ?? defaultModelOrder.length) -
          (defaultRanks.get(rightModel) ?? defaultModelOrder.length)
      )
  }, [defaultModelOrder, props.modelsByGroup, props.value])

  const firstConflict = conflicts[0]

  const handleSelect = (selectedValue: string) => {
    if (props.value.includes(selectedValue)) {
      props.onValueChange(
        props.value.filter((group) => group !== selectedValue)
      )
      return
    }
    if (props.value.length >= MAX_GROUP_CANDIDATES) return

    props.onValueChange([...props.value, selectedValue])
  }

  const moveGroup = (index: number, direction: -1 | 1) => {
    const nextIndex = index + direction
    if (nextIndex < 0 || nextIndex >= props.value.length) return

    const next = [...props.value]
    ;[next[index], next[nextIndex]] = [next[nextIndex], next[index]]
    props.onValueChange(next)
    const groupLabel =
      optionByValue.get(next[nextIndex])?.label ?? next[nextIndex]
    setAnnouncement(
      t('{{group}} is now priority {{priority}}', {
        group: groupLabel,
        priority: nextIndex + 1,
      })
    )
  }

  const removeGroup = (group: string) => {
    props.onValueChange(props.value.filter((item) => item !== group))
  }

  return (
    <div className='flex flex-col gap-3'>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger
          render={
            <Button
              type='button'
              variant='outline'
              role='combobox'
              aria-expanded={open}
              aria-label={
                props.placeholder ??
                (props.id ? undefined : t('Available groups'))
              }
              aria-describedby={props['aria-describedby']}
              aria-invalid={props['aria-invalid']}
              id={props.id}
              onBlur={props.onBlur}
              ref={props.ref}
              disabled={props.disabled}
              className='h-auto min-h-10 w-full justify-between px-3 py-2'
            />
          }
        >
          <span className='text-muted-foreground min-w-0 flex-1 text-start text-xs whitespace-normal'>
            {props.placeholder ?? t('Search and add groups')}
          </span>
          <span className='flex shrink-0 items-center gap-2'>
            <Badge variant='secondary'>
              {t('{{count}} selected', { count: props.value.length })}
            </Badge>
            <ChevronsUpDown aria-hidden='true' />
          </span>
        </PopoverTrigger>
        <PopoverContent
          className='w-[var(--anchor-width)] overflow-hidden p-0'
          onWheel={(event) => event.stopPropagation()}
        >
          <Command
            shouldFilter={false}
            className='px-0 [&_[data-slot=command-input-wrapper]]:px-0'
          >
            <CommandInput
              value={searchValue}
              onValueChange={setSearchValue}
              placeholder={t('Search groups...')}
            />
            <CommandList className='max-h-80'>
              <CommandEmpty>{t('No group found.')}</CommandEmpty>
              <CommandGroup className='px-0 [&_[cmdk-group-items]]:space-y-1.5'>
                {filteredOptions.map((option) => {
                  const selected = props.value.includes(option.value)
                  return (
                    <RoutingGroupCard
                      key={option.value}
                      mode='search'
                      option={option}
                      selected={selected}
                      disabled={
                        props.disabled ||
                        (!selected &&
                          (props.value.length >= MAX_GROUP_CANDIDATES ||
                            (!props.allowMixedGroups &&
                              props.value.some(
                                (name) =>
                                  optionByValue.get(name)?.groupType !==
                                  option.groupType
                              ))))
                      }
                      onSelect={() => handleSelect(option.value)}
                      showTestButton={props.modelsByGroup !== undefined}
                    />
                  )
                })}
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>

      <Reorder.Group
        as='div'
        axis='y'
        values={props.value}
        onReorder={props.onValueChange}
        className='flex flex-col gap-2'
      >
        {props.value.map((group, index) => (
          <RoutingGroupRow
            key={group}
            group={group}
            index={index}
            total={props.value.length}
            disabled={props.disabled}
            option={optionByValue.get(group)}
            showTestButton={props.modelsByGroup !== undefined}
            onMove={moveGroup}
            onRemove={removeGroup}
          />
        ))}
      </Reorder.Group>

      <span className='sr-only' aria-live='polite'>
        {announcement}
      </span>

      {firstConflict && (
        <Alert role='status'>
          <TriangleAlert aria-hidden='true' />
          <AlertTitle>
            {t('{{count}} models appear in multiple groups', {
              count: conflicts.length,
            })}
          </AlertTitle>
          <AlertDescription>
            <span className='block'>
              {t(
                'The first group is used first; retryable failures follow the order below.'
              )}
            </span>
            <span className='mt-1 flex flex-wrap items-center gap-1 font-mono text-xs'>
              <span>{firstConflict[0]}:</span>
              {firstConflict[1].map((group, index) => (
                <span key={group} className='inline-flex items-center gap-1'>
                  {index > 0 && <span aria-hidden='true'>-&gt;</span>}
                  <span>{optionByValue.get(group)?.label ?? group}</span>
                  <GroupRatioBadge ratio={optionByValue.get(group)?.ratio} />
                </span>
              ))}
            </span>
          </AlertDescription>
        </Alert>
      )}

      {props.modelsByGroup && (
        <Alert role='status'>
          {props.value.length > 1 ? (
            <Route aria-hidden='true' />
          ) : (
            <CircleDollarSign aria-hidden='true' />
          )}
          <AlertTitle>{t('Billing follows the successful group')}</AlertTitle>
          <AlertDescription>
            {t(
              'This API Key shares one quota balance. Each successful request uses the multiplier of the group that served it.'
            )}
          </AlertDescription>
        </Alert>
      )}
    </div>
  )
}
