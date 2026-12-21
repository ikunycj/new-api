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
import { ArrowDown01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { type ReactNode, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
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

import type { ApiKey } from '../types'

type ApiKeyComboboxProps = {
  apiKeys: ApiKey[]
  children?: ReactNode
  id: string
  disabled: boolean
  onValueChange: (apiKey: ApiKey) => void
  value?: ApiKey
}

export function ApiKeyCombobox(props: ApiKeyComboboxProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            id={props.id}
            type='button'
            variant={props.children ? 'ghost' : 'outline'}
            role='combobox'
            aria-expanded={open}
            disabled={props.disabled}
            className={
              props.children
                ? 'bg-muted hover:bg-muted/80 h-auto min-h-11 w-full justify-start gap-2 px-3.5 py-2 font-normal'
                : 'h-10 w-full justify-between font-normal'
            }
          />
        }
      >
        {props.children ?? (
          <span className='min-w-0 flex-1 truncate text-left text-sm'>
            {props.value?.name || t('Select API Key')}
          </span>
        )}
        <HugeiconsIcon
          icon={ArrowDown01Icon}
          data-icon='inline-end'
          aria-hidden='true'
        />
      </PopoverTrigger>
      <PopoverContent
        align='start'
        className='max-h-(--available-height) w-[var(--anchor-width)] max-w-(--available-width) overflow-hidden p-0'
        onWheel={(event) => event.stopPropagation()}
        onTouchMove={(event) => event.stopPropagation()}
      >
        <Command>
          <CommandInput placeholder={t('Search API keys...')} />
          <CommandList className='max-h-[min(360px,calc(var(--available-height)-2.5rem))]'>
            <CommandEmpty>{t('No enabled tokens available')}</CommandEmpty>
            <CommandGroup>
              {props.apiKeys.map((apiKey) => (
                <CommandItem
                  key={apiKey.id}
                  value={`${apiKey.name} ${apiKey.key} ${apiKey.id}`}
                  data-checked={apiKey.id === props.value?.id}
                  onSelect={() => {
                    props.onValueChange(apiKey)
                    setOpen(false)
                  }}
                  className='items-start py-2'
                >
                  <span className='min-w-0 flex-1'>
                    <span className='block truncate text-sm font-medium'>
                      {apiKey.name}
                    </span>
                    <code className='text-muted-foreground mt-0.5 block truncate text-xs'>
                      {props.children
                        ? `sk-••••${apiKey.key.slice(-4)}`
                        : apiKey.key}
                    </code>
                  </span>
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
