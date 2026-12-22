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
import { Plus, Search } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { GroupTags } from '@/components/group-tags'
import { Button } from '@/components/ui/button'
import {
  Combobox,
  ComboboxCollection,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  useComboboxAnchor,
} from '@/components/ui/combobox'
import { getGroupTagColor, type PricingGroupTag } from '@/lib/group-tags'
import { cn } from '@/lib/utils'

type PricingGroupTagFieldProps = {
  tags: PricingGroupTag[]
  value: number[]
  onChange: (ids: number[]) => void
}

export function PricingGroupTagField(props: PricingGroupTagFieldProps) {
  const { t } = useTranslation()

  const anchor = useComboboxAnchor()
  const [search, setSearch] = useState('')
  const query = search.trim().toLowerCase()
  const matches = query
    ? props.tags.filter((tag) => tag.name.toLowerCase().includes(query))
    : props.tags
  const selectedIds = new Set(props.value)
  const selected = props.tags.filter((tag) => selectedIds.has(tag.id))

  return (
    <div role='group' aria-label={t('Group tags')} className='space-y-2'>
      <div className='flex h-6 items-center gap-2 whitespace-nowrap'>
        <span className='text-sm font-medium'>{t('Group tags')}</span>
        <span className='text-muted-foreground text-xs'>{t('Optional')}</span>
        <GroupTags tags={selected} className='min-w-0 flex-1' />
        <span
          aria-live='polite'
          className='text-muted-foreground ml-auto text-xs'
        >
          {t('{{amount}} selected', { amount: selected.length })}
        </span>
        {selected.length > 0 && (
          <Button
            type='button'
            size='xs'
            variant='link'
            className='h-4 rounded-none border-l pr-0 pl-2'
            onClick={() => props.onChange([])}
          >
            {t('Clear')}
          </Button>
        )}
      </div>
      {props.tags.length > 0 && (
        <Combobox
          multiple
          items={props.tags}
          filteredItems={matches}
          inputValue={search}
          onInputValueChange={setSearch}
          value={selected}
          itemToStringLabel={(tag) => tag.name}
          onValueChange={(next, details) => {
            if (details.reason === 'escape-key') {
              details.cancel()
              details.allowPropagation()
              return
            }
            props.onChange(next.map((tag) => tag.id))
          }}
          onOpenChange={(open, details) => {
            if (!open && details.reason === 'item-press') details.cancel()
          }}
        >
          <div ref={anchor}>
            <ComboboxInput
              type='search'
              aria-label={t('Search existing tags')}
              placeholder={t('Search existing tags')}
              showTrigger={false}
              className='h-9 [&>input]:pl-9'
            >
              <Search
                aria-hidden='true'
                className='text-muted-foreground pointer-events-none absolute left-3 size-4'
              />
            </ComboboxInput>
          </div>
          <ComboboxContent anchor={anchor}>
            <ComboboxList className='flex max-h-[min(13rem,var(--available-height))] flex-wrap gap-2 p-3'>
              <ComboboxCollection>
                {(tag: PricingGroupTag) => {
                  const color = getGroupTagColor(tag.color)
                  return (
                    <ComboboxItem
                      key={tag.id}
                      value={tag}
                      style={color.style}
                      className={cn(
                        'h-8 w-fit cursor-pointer rounded-[8px] pr-7 pl-2.5 text-[13px] font-medium transition-shadow aria-selected:ring-1 aria-selected:ring-current aria-selected:ring-inset data-highlighted:ring-2 data-highlighted:ring-ring/40',
                        color.className
                      )}
                    >
                      {tag.name}
                      {!selectedIds.has(tag.id) && (
                        <Plus
                          aria-hidden='true'
                          className='absolute right-2 size-3.5 opacity-70'
                        />
                      )}
                    </ComboboxItem>
                  )
                }}
              </ComboboxCollection>
            </ComboboxList>
            <ComboboxEmpty className='py-5'>
              {t('No matching tags')}
            </ComboboxEmpty>
          </ComboboxContent>
        </Combobox>
      )}
      <p className='text-muted-foreground text-xs leading-5'>
        {props.tags.length
          ? t(
              'Select as many tags as needed. Manage names and colors under Group tags.'
            )
          : t('Create tags under Group management → Group tags first.')}
      </p>
    </div>
  )
}
