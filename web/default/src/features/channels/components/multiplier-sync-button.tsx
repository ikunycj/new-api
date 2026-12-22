import { RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

export function MultiplierSyncButton(props: {
  enabled: boolean
  disabled?: boolean
  onToggle: () => void
}) {
  const { t } = useTranslation()

  return (
    <Button
      type='button'
      size='sm'
      variant={props.enabled ? 'secondary' : 'destructive'}
      className={
        props.enabled
          ? 'bg-green-100 text-green-800 hover:bg-green-200 dark:bg-green-950 dark:text-green-300 dark:hover:bg-green-900'
          : 'line-through'
      }
      aria-pressed={props.enabled}
      title={
        props.enabled
          ? t('Disable automatic channel multiplier sync')
          : t('Sync multipliers from the upstream provider every hour')
      }
      disabled={props.disabled}
      onClick={props.onToggle}
    >
      <RefreshCw aria-hidden='true' />
      {t('Auto sync')}
    </Button>
  )
}
