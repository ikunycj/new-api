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
import { ChevronsUpDown } from 'lucide-react'
import { useMemo, useState, type ComponentProps } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { cn } from '@/lib/utils'

type ApiKeyModelPickerProps = Pick<
  ComponentProps<typeof Button>,
  'id' | 'aria-describedby' | 'aria-invalid' | 'disabled'
> & {
  models: string[]
  selected: string[]
  recommended: ReadonlySet<string>
  onChange: (models: string[]) => void
}

export function ApiKeyModelPicker({
  models,
  selected,
  recommended,
  onChange,
  ...buttonProps
}: ApiKeyModelPickerProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const selectedSet = useMemo(() => new Set(selected), [selected])
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            type='button'
            variant='outline'
            {...buttonProps}
            aria-label={t('Model list')}
            className='w-full justify-between'
          />
        }
      >
        {t('{{count}} selected', { count: selected.length })}
        <ChevronsUpDown aria-hidden='true' />
      </PopoverTrigger>
      <PopoverContent
        align='start'
        className='w-(--anchor-width) overflow-hidden p-0'
        onWheel={(event) => event.stopPropagation()}
      >
        {open && (
          <Command
            filter={(value, search) =>
              Number(value.toLowerCase().includes(search.trim().toLowerCase()))
            }
          >
            <CommandInput
              placeholder={t('Search models...')}
              aria-label={t('Search models')}
            />
            <CommandList
              className='max-h-[min(18rem,calc(var(--available-height)-2.5rem))]'
              aria-multiselectable='true'
            >
              <CommandEmpty>{t('No matching results')}</CommandEmpty>
              {models.map((model) => (
                <CommandItem
                  key={model}
                  value={model}
                  aria-checked={selectedSet.has(model)}
                  data-checked={selectedSet.has(model)}
                  className={cn(
                    recommended.has(model) &&
                      'bg-emerald-50 text-emerald-900 data-selected:bg-emerald-100 data-selected:text-emerald-950 dark:bg-emerald-950 dark:text-emerald-100 dark:data-selected:bg-emerald-900 dark:data-selected:text-emerald-50'
                  )}
                  onSelect={() =>
                    onChange(
                      selectedSet.has(model)
                        ? selected.filter((item) => item !== model)
                        : [...selected, model]
                    )
                  }
                >
                  <span
                    className={cn(
                      'min-w-0 flex-1 truncate',
                      recommended.has(model) &&
                        'font-medium motion-safe:animate-pulse motion-safe:[animation-iteration-count:2]'
                    )}
                  >
                    {model}
                  </span>
                  {recommended.has(model) && (
                    <Badge
                      variant='outline'
                      className='border-emerald-300 bg-emerald-100 text-emerald-800 dark:border-emerald-600 dark:bg-emerald-900 dark:text-emerald-100'
                    >
                      {t('Recommended')}
                    </Badge>
                  )}
                </CommandItem>
              ))}
            </CommandList>
          </Command>
        )}
      </PopoverContent>
    </Popover>
  )
}
