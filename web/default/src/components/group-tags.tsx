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
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { getGroupTagColor, type PricingGroupTag } from '@/lib/group-tags'
import { cn } from '@/lib/utils'

export function GroupTag(props: {
  tag: Pick<PricingGroupTag, 'name' | 'color'>
  className?: string
}) {
  const color = getGroupTagColor(props.tag.color)
  return (
    <span
      style={color.style}
      className={cn(
        'inline-flex h-5 shrink-0 items-center rounded-[5px] px-1.5 text-[11.5px]! leading-none font-medium whitespace-nowrap',
        color.className,
        props.className
      )}
    >
      {props.tag.name}
    </span>
  )
}

type GroupTagsProps = {
  tags?: PricingGroupTag[]
  selectedIds?: number[]
  inlineLimit?: number
  className?: string
}

const counterClass =
  'inline-flex h-5 shrink-0 items-center rounded-[5px] bg-muted px-1.5 text-[11.5px]! leading-none font-medium text-muted-foreground tabular-nums'

export function GroupTags(props: GroupTagsProps) {
  if (!props.tags?.length) return null
  return <GroupTagStrip {...props} tags={props.tags} />
}

function GroupTagStrip(props: GroupTagsProps & { tags: PricingGroupTag[] }) {
  const { t } = useTranslation()
  const [capacity, setCapacity] = useState(props.tags.length)
  const [expanded, setExpanded] = useState(false)
  const tags = useMemo(() => {
    const selected = new Set(props.selectedIds)
    const ordered = selected.size
      ? [...props.tags].sort(
          (a, b) => Number(selected.has(b.id)) - Number(selected.has(a.id))
        )
      : props.tags
    return ordered.map((tag) => (
      <GroupTag
        key={tag.id}
        tag={tag}
        className={
          selected.has(tag.id) ? 'ring-1 ring-current/60 ring-inset' : undefined
        }
      />
    ))
  }, [props.tags, props.selectedIds])

  // Keep the full row measurable when the visible row folds or the font changes.
  const measure = useCallback(
    (container: HTMLSpanElement | null) => {
      if (!container) return
      const row = container.children[0]
      const counter = row.children[tags.length]
      const update = () => {
        const available = container.getBoundingClientRect().width
        const bounds = row.getBoundingClientRect()
        let count = tags.length
        if (bounds.width > available) {
          // The next badge starts exactly where the overflow count would go.
          const limit =
            bounds.left + available - counter.getBoundingClientRect().width
          count = 0
          while (
            count + 1 < tags.length &&
            row.children[count + 1].getBoundingClientRect().left <= limit
          ) {
            count++
          }
        }
        setCapacity(count)
      }
      const observer = new ResizeObserver(update)
      observer.observe(container)
      observer.observe(row)
      observer.observe(counter)
      update()
      return () => observer.disconnect()
    },
    [tags]
  )

  const visible = Math.min(capacity, props.inlineLimit ?? tags.length)
  const hidden = tags.length - visible
  const title = t('All group tags · {{total}}', { total: tags.length })
  const measurement = (
    <span
      aria-hidden='true'
      className='invisible relative inline-flex shrink-0 gap-1'
    >
      {tags}
      <span className={cn(counterClass, 'absolute start-0')}>
        +{Math.max(1, hidden)}
      </span>
    </span>
  )
  if (props.inlineLimit !== undefined) {
    return (
      <span
        className={cn('relative flex min-w-0 flex-wrap gap-1', props.className)}
      >
        <span
          ref={measure}
          className='pointer-events-none absolute inset-x-0 flex overflow-hidden'
        >
          {measurement}
        </span>
        {expanded ? tags : tags.slice(0, visible)}
        {hidden > 0 && (
          <button
            type='button'
            className={cn(
              counterClass,
              'hover:text-foreground focus-visible:ring-ring focus-visible:ring-2'
            )}
            aria-label={expanded ? t('Collapse') : title}
            aria-expanded={expanded}
            onClick={() => setExpanded(!expanded)}
          >
            {expanded ? t('Collapse') : `+${hidden}`}
          </button>
        )}
      </span>
    )
  }
  return (
    <span
      ref={measure}
      className={cn(
        'pointer-events-none relative inline-flex h-5 max-w-full min-w-7 overflow-hidden',
        props.className
      )}
    >
      {measurement}
      {hidden > 0 ? (
        <Popover>
          <PopoverTrigger
            nativeButton={false}
            render={<span />}
            openOnHover
            delay={100}
            closeDelay={100}
            aria-label={title}
            className='focus-visible:ring-ring pointer-events-auto absolute start-0 top-0 inline-flex cursor-help gap-1 rounded-[5px] focus-visible:ring-2 focus-visible:outline-none focus-visible:ring-inset'
            onPointerDown={(event) => event.stopPropagation()}
            onClick={(event) => event.stopPropagation()}
            onKeyDown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.stopPropagation()
              }
            }}
          >
            {tags.slice(0, visible)}
            <span className={counterClass}>+{hidden}</span>
          </PopoverTrigger>
          <PopoverContent
            initialFocus={false}
            aria-label={title}
            sideOffset={7}
            className='max-h-[min(20rem,var(--available-height))] w-76 max-w-[calc(100vw-1.5rem)] gap-2 overflow-auto overscroll-contain rounded-[10px] p-3'
            onClick={(event) => event.stopPropagation()}
          >
            <strong className='text-xs font-semibold'>{title}</strong>
            <span className='flex flex-wrap gap-1.5'>{tags}</span>
          </PopoverContent>
        </Popover>
      ) : (
        <span className='absolute start-0 top-0 inline-flex gap-1'>{tags}</span>
      )}
    </span>
  )
}
