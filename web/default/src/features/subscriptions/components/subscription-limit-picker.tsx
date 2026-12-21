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
import { X } from 'lucide-react'
import { useRef, useState } from 'react'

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
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

import type { groupLimitChoices } from '../lib/plan-form'
import type { QuotaLimit } from '../types'

const scopes = ['vendor', 'model'] as const

export function SubscriptionLimitPicker(props: {
  choices?: ReturnType<typeof groupLimitChoices>
  existing: QuotaLimit[]
  onCancel: () => void
  onAdd: (limits: QuotaLimit[]) => void
}) {
  const input = useRef<HTMLInputElement>(null)
  const [selected, setSelected] = useState<string[]>([])
  const [search, setSearch] = useState('')
  const existing = new Set(
    props.existing.map((rule) => `${rule.scope}:${rule.target}`)
  )
  const choices = scopes.flatMap((scope) =>
    (props.choices?.[scope] ?? [])
      .map((item) => ({ ...item, scope, id: `${scope}:${item.value}` }))
      .filter((item) => !existing.has(item.id))
  )
  const checked = choices.filter((item) => selected.includes(item.id))
  const toggle = (id: string) => {
    setSelected((ids) =>
      ids.includes(id) ? ids.filter((key) => key !== id) : [...ids, id]
    )
    setSearch('')
    input.current?.focus()
  }
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onCancel()
      }}
    >
      <DialogContent
        className='flex max-h-[85dvh] min-w-0 flex-col gap-3 sm:max-w-md'
        initialFocus={input}
        finalFocus={false}
        showCloseButton={false}
      >
        <DialogHeader className='gap-1.5'>
          <DialogTitle>添加上限</DialogTitle>
          <DialogDescription className='sr-only'>
            可多选厂商和模型，添加后分别填写额度。
          </DialogDescription>
        </DialogHeader>
        <Command
          label='搜索厂商或模型'
          loop
          className='h-auto min-h-0 border'
          filter={(_value, search, keywords) =>
            keywords?.some((text) =>
              text.toLowerCase().includes(search.trim().toLowerCase())
            )
              ? 1
              : 0
          }
        >
          <CommandInput
            ref={input}
            value={search}
            onValueChange={setSearch}
            placeholder='搜索厂商或模型'
            className='min-w-0 text-base sm:text-sm'
          />
          <CommandList className='mt-1 h-[min(38dvh,19rem)] max-h-none min-h-0 overscroll-contain'>
            <CommandEmpty className='text-muted-foreground py-8 text-xs'>
              {!props.choices && '正在加载…'}
              {props.choices &&
                (choices.length
                  ? '没有匹配的厂商或模型'
                  : '此分组已没有可添加的选项')}
            </CommandEmpty>
            {scopes.map((scope) => (
              <CommandGroup
                key={scope}
                heading={scope === 'vendor' ? '模型厂商' : '模型'}
              >
                {choices
                  .filter((item) => item.scope === scope)
                  .map((item) => (
                    <CommandItem
                      key={item.id}
                      value={item.id}
                      keywords={[item.label]}
                      data-checked={selected.includes(item.id)}
                      aria-checked={selected.includes(item.id)}
                      onSelect={() => toggle(item.id)}
                      className='data-[checked=true]:bg-primary/10 data-[checked=true]:text-primary min-h-10 cursor-pointer sm:min-h-9'
                    >
                      <span className='min-w-0 wrap-anywhere'>
                        {item.label}
                      </span>
                    </CommandItem>
                  ))}
              </CommandGroup>
            ))}
          </CommandList>
        </Command>
        <div className='flex h-8 shrink-0 items-center gap-1.5 overflow-x-auto'>
          {!checked.length && (
            <span className='text-muted-foreground text-xs'>
              可多选厂商和模型，添加后分别填写额度。
            </span>
          )}
          {checked.map((item) => (
            <Button
              key={item.id}
              type='button'
              variant='secondary'
              size='sm'
              className='h-7 max-w-full shrink-0 gap-1 px-2 text-xs'
              aria-label={`取消选择 ${item.label}`}
              onClick={() => toggle(item.id)}
            >
              <span className='truncate'>{item.label}</span>
              <X className='size-3' aria-hidden />
            </Button>
          ))}
        </div>
        <div className='flex items-center justify-end gap-2'>
          <span className='text-muted-foreground me-auto hidden text-xs sm:inline'>
            ↑ ↓ 切换，回车选择
          </span>
          <Button type='button' variant='outline' onClick={props.onCancel}>
            取消
          </Button>
          <Button
            type='button'
            disabled={!checked.length}
            onClick={() =>
              props.onAdd(
                checked.map((item) => ({
                  scope: item.scope,
                  target: item.value,
                  label: item.label,
                  quota_5h: 0,
                  quota_7d: 0,
                }))
              )
            }
          >
            {checked.length ? `添加 ${checked.length} 项` : '确认添加'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
