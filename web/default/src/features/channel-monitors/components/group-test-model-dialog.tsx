/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { ChevronsUpDown, RotateCcw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { useAuthStore } from '@/stores/auth-store'

import {
  groupTestModelKey,
  resolveGroupTestModel,
} from '../lib/group-test-model'
import type { GroupStatusMonitor } from '../types'

type GroupTestModelDialogProps = {
  monitor: GroupStatusMonitor
  groupName?: string
  title: string
  disabled: boolean
  onClose: () => void
  onStart: (testModel?: string) => void
}

export function GroupTestModelDialog(props: GroupTestModelDialogProps) {
  const { t } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const monitor = props.monitor
  const defaultModel = monitor.test_model
  const storageKey =
    userId == null ? null : groupTestModelKey(userId, monitor.id)
  const [choice, setChoice] = useState(() => {
    if (!storageKey) return null
    try {
      return localStorage.getItem(storageKey)
    } catch {
      // The test still works when browser storage is disabled.
      return null
    }
  })
  const [pickerOpen, setPickerOpen] = useState(false)
  const selected = resolveGroupTestModel(monitor, choice)
  const modelCount = t('{{count}} models', {
    count: monitor.test_models.length,
  })
  const start = () => {
    const override = selected === defaultModel ? undefined : selected
    if (storageKey) {
      try {
        if (override) localStorage.setItem(storageKey, override)
        else localStorage.removeItem(storageKey)
      } catch {
        toast.warning(t('This browser could not remember the test model.'))
      }
    }
    props.onStart(override)
    props.onClose()
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <DialogContent className='max-h-[90dvh] grid-cols-[minmax(0,1fr)] gap-3 overflow-y-auto sm:max-w-sm'>
        <DialogHeader className='gap-1.5 pe-8'>
          <DialogTitle className='flex items-center gap-2 leading-6'>
            <span className='shrink-0'>{props.title}</span>
            <span className='text-muted-foreground truncate text-sm font-normal'>
              {props.groupName || monitor.pricing_group}
            </span>
          </DialogTitle>
          <DialogDescription className='text-xs leading-5'>
            {t(
              'Your test model is remembered in this browser only. Group monitoring stays unchanged.'
            )}
          </DialogDescription>
        </DialogHeader>
        <div className='flex min-w-0 items-center gap-2'>
          <span className='text-muted-foreground shrink-0 text-xs'>
            {t('Test model')}
          </span>
          <span className='text-muted-foreground text-xs'>{modelCount}</span>
          <Button
            type='button'
            variant='ghost'
            size='xs'
            className='ms-auto shrink-0 text-xs'
            disabled={selected === defaultModel}
            onClick={() => setChoice(null)}
          >
            <RotateCcw aria-hidden='true' />
            {t('Reset to default')}
          </Button>
        </div>
        <Popover open={pickerOpen} onOpenChange={setPickerOpen}>
          <PopoverTrigger
            render={
              <Button
                type='button'
                variant='outline'
                aria-label={`${t('Test model')} ${selected}`}
                title={selected}
                className='h-9 w-full min-w-0 justify-between gap-2 pointer-coarse:h-11'
              />
            }
          >
            <span className='truncate' aria-live='polite'>
              {selected}
            </span>
            <ChevronsUpDown
              aria-hidden='true'
              className='text-muted-foreground size-4'
            />
          </PopoverTrigger>
          <PopoverContent
            align='start'
            side='bottom'
            collisionPadding={8}
            className='w-(--anchor-width) overflow-hidden p-0'
            onWheel={(event) => event.stopPropagation()}
          >
            <Command
              label={t('Test model')}
              defaultValue={selected}
              filter={(value, search) =>
                Number(
                  value.toLowerCase().includes(search.trim().toLowerCase())
                )
              }
            >
              <CommandInput
                placeholder={t('Search models...')}
                aria-label={t('Search models')}
              />
              <CommandList className='max-h-[min(14rem,calc(var(--available-height)-3rem))] p-1'>
                <CommandEmpty>
                  {monitor.test_models.length
                    ? t('No models found')
                    : t('No available models')}
                </CommandEmpty>
                {monitor.test_models.map((model) => (
                  <CommandItem
                    key={model}
                    value={model}
                    aria-checked={selected === model}
                    data-checked={selected === model}
                    className='data-[checked=true]:bg-primary/10 data-[checked=true]:text-primary min-h-9 cursor-pointer pointer-coarse:min-h-11'
                    onSelect={() => {
                      setChoice(model)
                      setPickerOpen(false)
                    }}
                  >
                    <span className='min-w-0 break-all'>{model}</span>
                    {model === defaultModel && (
                      <span className='text-muted-foreground shrink-0 text-xs'>
                        {t('Default')}
                      </span>
                    )}
                  </CommandItem>
                ))}
              </CommandList>
            </Command>
          </PopoverContent>
        </Popover>
        <DialogFooter className='mt-1 flex-row items-stretch justify-end'>
          <Button
            type='button'
            variant='outline'
            className='h-auto min-h-11'
            onClick={props.onClose}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            className='h-auto min-h-11 min-w-0 shrink flex-col gap-0.5 px-4 py-1.5 leading-5 whitespace-normal'
            disabled={props.disabled}
            onClick={start}
          >
            <span>{t('Start test')}</span>
            <span className='text-xs leading-4 font-normal'>
              {t('May use your quota')}
            </span>
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
