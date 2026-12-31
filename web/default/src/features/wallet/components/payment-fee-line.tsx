import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { formatCurrency } from '../lib'
import type { PaymentFee, WaffoPancakeCurrency } from '../types'

export function PaymentFeeLine(props: {
  fee: PaymentFee
  currency: WaffoPancakeCurrency
  className?: string
}) {
  const { t } = useTranslation()
  const fixed = Number(props.fee.fixed_amount)
  let rate = `${props.fee.rate_percent}%`
  if (fixed > 0) {
    rate += ` + ${formatCurrency(fixed, props.currency, 'narrowSymbol', 2)}`
  }

  return (
    <div className={cn('flex items-baseline gap-1.5', props.className)}>
      <span className='text-muted-foreground'>
        {t('Payment fee ({{rate}})', { rate })}
      </span>
      <span className='text-foreground font-medium whitespace-nowrap tabular-nums'>
        {formatCurrency(props.fee.amount, props.currency, 'narrowSymbol', 2)}
      </span>
    </div>
  )
}
