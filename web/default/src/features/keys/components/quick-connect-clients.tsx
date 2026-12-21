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
import { Check, ChevronDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { FieldLegend, FieldSet } from '@/components/ui/field'

import { CC_SWITCH_APPS, type CCSwitchApp } from '../lib/model-catalog'
import { CCSwitchAppIcon } from './cc-switch-app-icon'

const featured: CCSwitchApp[] = ['codex', 'dsh', 'claude']
const otherClients = (Object.keys(CC_SWITCH_APPS) as CCSwitchApp[]).filter(
  (client) => !featured.includes(client)
)

const clientButton =
  'border-input bg-popover h-9 min-w-0 gap-1 rounded-full px-1.5 text-xs aria-pressed:border-primary aria-pressed:bg-primary/10 aria-pressed:text-primary sm:h-8 sm:gap-1.5 sm:px-2.5 sm:text-[0.8125rem]'

export function QuickConnectClients(props: {
  app: CCSwitchApp
  disabled: boolean
  onChange: (app: CCSwitchApp) => void
}) {
  const { t } = useTranslation()
  const moreSelected = !featured.includes(props.app)
  return (
    <FieldSet disabled={props.disabled} className='min-w-0'>
      <FieldLegend variant='label'>{t('Select client')}</FieldLegend>
      <div className='grid grid-cols-[auto_auto] justify-start gap-1.5 sm:flex sm:flex-wrap'>
        {featured.map((client) => (
          <Button
            key={client}
            variant='outline'
            className={clientButton}
            aria-pressed={props.app === client}
            onClick={() => props.onChange(client)}
          >
            <CCSwitchAppIcon app={client} />
            <span className='truncate'>{CC_SWITCH_APPS[client].label}</span>
            {props.app === client && (
              <Check aria-hidden className='hidden size-3.5 sm:block' />
            )}
          </Button>
        ))}
        <DropdownMenu>
          <DropdownMenuTrigger
            disabled={props.disabled}
            render={
              <Button
                variant='outline'
                className={clientButton}
                aria-pressed={moreSelected}
              />
            }
          >
            {moreSelected && <CCSwitchAppIcon app={props.app} />}
            <span className='truncate'>
              {moreSelected ? CC_SWITCH_APPS[props.app].label : t('More')}
            </span>
            <ChevronDown aria-hidden />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align='end'
            className='max-h-[min(20rem,var(--available-height))] w-56'
          >
            {otherClients.map((client) => (
              <DropdownMenuItem
                key={client}
                onClick={() => props.onChange(client)}
                className='min-h-9 gap-2'
              >
                <CCSwitchAppIcon app={client} />
                {CC_SWITCH_APPS[client].label}
                {props.app === client && (
                  <Check aria-hidden className='ms-auto' />
                )}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </FieldSet>
  )
}
