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
import { RotateCcw } from 'lucide-react'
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
  const [search, setSearch] = useState('')
  const selected = resolveGroupTestModel(monitor, choice)
  const models = [
    defaultModel,
    ...monitor.test_models.filter((model) => model !== defaultModel),
  ]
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
      <DialogContent className='max-h-[90dvh] grid-cols-[minmax(0,1fr)] gap-3 overflow-y-auto sm:max-w-md'>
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
          <strong
            className='truncate text-sm font-medium'
            title={selected}
            aria-live='polite'
          >
            {selected}
          </strong>
          <Button
            type='button'
            variant='ghost'
            size='xs'
            className='ms-auto shrink-0 text-xs'
            disabled={selected === defaultModel && !search}
            onClick={() => {
              setChoice(null)
              setSearch('')
            }}
          >
            <RotateCcw aria-hidden='true' />
            {t('Reset to default')}
          </Button>
        </div>
        <Command
          label={t('Test model')}
          className='h-auto border'
          defaultValue={selected}
        >
          {models.length > 1 && (
            <CommandInput
              value={search}
              onValueChange={setSearch}
              placeholder={t('Search models...')}
              aria-label={t('Search models')}
            />
          )}
          <CommandList className='max-h-[min(35dvh,14rem)] p-1'>
            <CommandEmpty>{t('No models found')}</CommandEmpty>
            {models.map((model) => (
              <CommandItem
                key={model}
                value={model}
                data-checked={selected === model}
                className='data-[checked=true]:bg-primary/10 data-[checked=true]:text-primary min-h-9 cursor-pointer pointer-coarse:min-h-11'
                onSelect={() => {
                  setChoice(model)
                  setSearch('')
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
        <DialogFooter className='mt-1 flex-row justify-end'>
          <Button type='button' variant='outline' onClick={props.onClose}>
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            disabled={props.disabled || !!search.trim()}
            onClick={start}
          >
            {t('Start test')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
