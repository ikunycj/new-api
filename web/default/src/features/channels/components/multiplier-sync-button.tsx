import { RefreshCw } from 'lucide-react'

import { Button } from '@/components/ui/button'

export function MultiplierSyncButton(props: {
  enabled: boolean
  disabled?: boolean
  onToggle: () => void
}) {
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
        props.enabled ? '关闭自动同步渠道倍率' : '开启后每小时从上游同步倍率'
      }
      disabled={props.disabled}
      onClick={props.onToggle}
    >
      <RefreshCw aria-hidden='true' />
      自动同步
    </Button>
  )
}
