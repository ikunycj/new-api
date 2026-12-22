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
import { ChevronDown, ChevronRight, Copy } from 'lucide-react'
import { memo, type ReactNode, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { GroupBadge } from '@/components/group-badge'
import { GroupTags } from '@/components/group-tags'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { DEFAULT_TOKEN_UNIT } from '../constants'
import { getDynamicPricingTiers } from '../lib/dynamic-price'
import { parseTags } from '../lib/filters'
import { isTokenBasedModel } from '../lib/model-helpers'
import type {
  PricingDisplayModel,
  PricingGroupSelection,
  TokenUnit,
} from '../types'
import { BasePrice } from './base-price'
import { ModelBillingModeBadge } from './model-billing-mode-badge'
import { GroupTooltip } from './pricing-group-tooltip'

export interface ModelCardProps {
  model: PricingDisplayModel
  groupSelection: PricingGroupSelection
  onClick: () => void
  priceRate?: number
  usdExchangeRate?: number
  tokenUnit?: TokenUnit
  showRechargePrice?: boolean
}

const TOKEN_COUNT_FORMAT = new Intl.NumberFormat(undefined, {
  maximumFractionDigits: 1,
})
function formatTokenCount(tokens: number): string {
  if (tokens >= 1_000_000) {
    return `${TOKEN_COUNT_FORMAT.format(tokens / 1_000_000)}M`
  }
  if (tokens >= 1_000) {
    return `${TOKEN_COUNT_FORMAT.format(tokens / 1_000)}K`
  }
  return TOKEN_COUNT_FORMAT.format(tokens)
}

export const ModelCard = memo(function ModelCard(props: ModelCardProps) {
  const { t } = useTranslation()
  const { copyToClipboard } = useCopyToClipboard()
  const [isGroupsExpanded, setIsGroupsExpanded] = useState(false)
  const tokenUnit = props.tokenUnit ?? DEFAULT_TOKEN_UNIT
  const priceRate = props.priceRate ?? 1
  const usdExchangeRate = props.usdExchangeRate ?? 1
  const showRechargePrice = props.showRechargePrice ?? false
  const tiers = getDynamicPricingTiers(props.model)
  const isTokenBased = tiers.length
    ? tiers.some((tier) => tier.billingUnit === 'token')
    : isTokenBasedModel(props.model)
  const priceProps = {
    model: props.model,
    tokenUnit,
    priceRate,
    usdExchangeRate,
    showRechargePrice,
  }
  const tags = parseTags(props.model.tags)
  const { matchingGroups, selectedIds, tags: groupTags } = props.groupSelection
  const displayGroups = matchingGroups?.length
    ? [...props.model.display_groups].sort(
        (a, b) =>
          Number(matchingGroups.includes(b.group)) -
          Number(matchingGroups.includes(a.group))
      )
    : props.model.display_groups
  const groupPreviewLimit = 3
  const canExpandGroups = displayGroups.length > groupPreviewLimit
  const visibleGroups = isGroupsExpanded
    ? displayGroups
    : displayGroups.slice(0, groupPreviewLimit)
  const hiddenGroupCount = Math.max(displayGroups.length - groupPreviewLimit, 0)
  const modelIconKey = props.model.icon || props.model.vendor_icon
  const modelIcon = modelIconKey ? getLobeIcon(modelIconKey, 28) : null
  const initial = props.model.model_name?.charAt(0).toUpperCase() || '?'

  const handleCopy = (e: React.MouseEvent) => {
    e.stopPropagation()
    copyToClipboard(props.model.model_name || '')
  }

  const metadata: { key: string; label: ReactNode; value: string }[] = []
  if (props.model.context_length && props.model.context_length > 0) {
    metadata.push({
      key: 'context',
      label: t('Context'),
      value: formatTokenCount(props.model.context_length),
    })
  }
  if (props.model.max_output_tokens && props.model.max_output_tokens > 0) {
    metadata.push({
      key: 'output',
      label: t('Max output'),
      value: formatTokenCount(props.model.max_output_tokens),
    })
  }
  if (props.model.release_date) {
    metadata.push({
      key: 'released',
      label: t('Released'),
      value: props.model.release_date,
    })
  }
  if (metadata.length < 3) {
    metadata.push({
      key: 'groups',
      label: (
        <GroupTooltip
          groups={displayGroups}
          groupTags={groupTags}
          render={
            <button
              type='button'
              className='relative cursor-pointer'
              onClick={props.onClick}
            />
          }
        >
          {t('Groups')}
        </GroupTooltip>
      ),
      value: displayGroups.length.toString(),
    })
  }
  if (metadata.length < 3) {
    metadata.push({
      key: 'pricing-type',
      label: t('Pricing Type'),
      value: !isTokenBased ? t('Per Request') : t('Token-based'),
    })
  }

  return (
    <article
      className={cn(
        'group relative flex min-h-76 flex-col rounded-lg border p-4 transition-colors',
        'hover:bg-muted/20'
      )}
    >
      <button
        type='button'
        aria-label={`${props.model.model_name} ${t('Details')}`}
        className='focus-visible:ring-ring absolute inset-0 cursor-pointer rounded-lg focus-visible:ring-2'
        onClick={props.onClick}
      />
      <header className='flex items-start justify-between gap-2'>
        <div className='flex min-w-0 items-center gap-2'>
          <div className='bg-muted/50 flex size-10 shrink-0 items-center justify-center rounded-lg'>
            {modelIcon || (
              <span className='text-muted-foreground text-sm font-bold'>
                {initial}
              </span>
            )}
          </div>
          <h3 className='text-foreground line-clamp-2 min-w-0 text-base leading-tight font-semibold wrap-anywhere'>
            {props.model.model_name}
          </h3>
        </div>

        <Tooltip>
          <TooltipTrigger
            render={
              <Button
                type='button'
                variant='ghost'
                size='icon'
                className='relative'
                onClick={handleCopy}
                aria-label={t('Copy')}
              />
            }
          >
            <Copy />
          </TooltipTrigger>
          <TooltipContent>{t('Copy')}</TooltipContent>
        </Tooltip>
      </header>

      {tags.length > 0 && (
        <div className='mt-3 flex flex-wrap items-center gap-1.5'>
          <Badge variant='outline' className='font-normal'>
            {tags[0]}
          </Badge>
          {tags.length > 1 && (
            <Badge variant='secondary'>+{tags.length - 1}</Badge>
          )}
        </div>
      )}

      <div className='mt-3 grid auto-cols-fr grid-flow-col gap-2'>
        {metadata.slice(0, 3).map((item) => (
          <div key={item.key} className='min-w-0'>
            <p className='text-muted-foreground truncate text-[11px]'>
              {item.label}
            </p>
            <p className='mt-1 truncate text-sm font-semibold'>{item.value}</p>
          </div>
        ))}
      </div>

      <Separator className='my-3' />

      <BasePrice {...priceProps} />

      <footer className='@container/prices mt-auto flex flex-col gap-1.5 pt-3'>
        <div className='flex min-w-0 flex-col gap-1.5'>
          <div
            className={cn(
              'flex min-w-0 flex-col gap-1.5',
              isGroupsExpanded && 'relative max-h-40 overflow-y-auto pr-1'
            )}
          >
            {visibleGroups.map((group) => (
              <div
                key={group.group}
                className={cn(
                  'grid grid-cols-[minmax(0,max-content)_minmax(0,1fr)] items-center gap-x-1.5 gap-y-1 text-xs',
                  groupTags[group.group]?.length &&
                    '@[310px]/prices:grid-cols-[minmax(0,max-content)_minmax(2rem,1fr)_minmax(0,max-content)]',
                  matchingGroups?.includes(group.group) &&
                    'bg-primary/5 -mx-1.5 rounded-md px-1.5 py-1'
                )}
              >
                <GroupBadge
                  group={group.group}
                  label={group.label}
                  ratio={group.ratio}
                  size='sm'
                />
                {groupTags[group.group]?.length > 0 && (
                  <GroupTags
                    tags={groupTags[group.group]}
                    selectedIds={selectedIds}
                    className='pointer-events-none col-span-full row-start-2 @[310px]/prices:col-auto @[310px]/prices:row-auto'
                  />
                )}
                <BasePrice {...priceProps} group={group} />
              </div>
            ))}
          </div>
          {canExpandGroups && (
            <Button
              type='button'
              variant='ghost'
              size='xs'
              className='text-muted-foreground relative w-fit px-1.5'
              onClick={() => setIsGroupsExpanded((expanded) => !expanded)}
              aria-expanded={isGroupsExpanded}
            >
              {isGroupsExpanded
                ? t('Collapse')
                : t('+{{count}} more', { count: hiddenGroupCount })}
              <ChevronDown
                className={cn(
                  'transition-transform',
                  isGroupsExpanded && 'rotate-180'
                )}
              />
            </Button>
          )}
        </div>
        <div className='flex items-center justify-between gap-2'>
          <ModelBillingModeBadge model={props.model} />
          <span className='inline-flex h-8 shrink-0 items-center gap-1 px-2 text-xs font-medium'>
            {t('Details')}
            <ChevronRight className='size-3.5' />
          </span>
        </div>
      </footer>
    </article>
  )
})
