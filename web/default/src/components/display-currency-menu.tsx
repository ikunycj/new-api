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
import { ChevronDown } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useDisplayCurrency } from '@/lib/currency'
import { cn } from '@/lib/utils'
import { useSystemConfigStore } from '@/stores/system-config-store'

export function DisplayCurrencyMenu(props: {
  balance?: ReactNode
  label?: string
  compact?: boolean
}) {
  const { t } = useTranslation()
  const currency = useDisplayCurrency()
  const mode = useSystemConfigStore(
    (state) => state.config.currency.quotaDisplayType
  )
  const setCurrency = useSystemConfigStore(
    (state) => state.setPreferredCurrency
  )
  if (mode !== 'CNY' && mode !== 'USD') {
    return props.balance ? (
      <span className='inline-flex px-2'>{props.balance}</span>
    ) : null
  }

  const currencyLabel = props.compact
    ? `${currency === 'CNY' ? '¥' : '$'} ${currency}`
    : `${t('Currency type')} · ${currency}`

  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger
        aria-label={props.label}
        title={t('Currency type')}
        className={
          props.balance
            ? 'hover:bg-accent focus-visible:ring-ring inline-flex h-6 items-center gap-0.5 rounded-full ps-2 pe-1 outline-none focus-visible:ring-2'
            : cn(
                'text-muted-foreground hover:bg-accent focus-visible:ring-ring inline-flex h-6 items-center gap-1 rounded-md border px-2 text-xs font-medium outline-none focus-visible:ring-2',
                props.compact && 'bg-card text-foreground/80 h-7'
              )
        }
      >
        {props.balance ?? currencyLabel}
        <ChevronDown className='text-muted-foreground size-3' aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent align='end'>
        <DropdownMenuRadioGroup value={currency} onValueChange={setCurrency}>
          <DropdownMenuRadioItem value='CNY'>¥ CNY</DropdownMenuRadioItem>
          <DropdownMenuRadioItem value='USD'>$ USD</DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
