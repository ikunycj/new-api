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
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { DisplayCurrencyMenu } from '@/components/display-currency-menu'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

export function HeaderWallet() {
  const { t } = useTranslation()
  const quota = useAuthStore((state) => state.auth.user?.quota)
  useSystemConfigStore((state) => state.preferredCurrency)
  useSystemConfigStore((state) => state.config.currency)
  const balance = formatQuotaWithCurrency(quota, { minimumFractionDigits: 2 })
  const amount = (
    <span
      className='max-w-20 truncate font-mono text-sm font-medium tabular-nums sm:max-w-32'
      title={balance}
    >
      <span className='sr-only'>{t('Balance')} </span>
      {balance}
    </span>
  )

  return (
    <div className='bg-background text-foreground inline-flex h-8 shrink-0 items-center gap-0.5 rounded-full border p-0.5'>
      <DisplayCurrencyMenu
        balance={amount}
        label={`${t('Balance')} ${balance} · ${t('Currency type')}`}
      />
      <Link
        to='/wallet'
        hash='wallet-add-funds'
        className='inline-flex h-6 shrink-0 items-center rounded-full bg-[#f6e7df] px-2.5 text-xs font-semibold whitespace-nowrap text-[#a94b2e] transition-colors hover:bg-[#f0d8ca] focus-visible:ring-2 focus-visible:ring-current focus-visible:outline-none dark:bg-[#463028] dark:text-[#ffb99d] dark:hover:bg-[#583a2e]'
      >
        {t('Recharge')}
      </Link>
    </div>
  )
}
