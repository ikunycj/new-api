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
import { ArrowUpRight, BookOpen, Bot, Check, Copy } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button, buttonVariants } from '@/components/ui/button'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'

import {
  CC_SWITCH_APPS,
  type CCSwitchApp,
  type CCSwitchModelField,
} from '../lib/model-catalog'
import { buildAgentInstructions, getManualGuide } from '../lib/quick-connect'

export function QuickConnectActions(props: {
  app: CCSwitchApp
  serverAddress: string
  models: Partial<Record<CCSwitchModelField, string>>
  validateModel: () => boolean
}) {
  const { t } = useTranslation()
  const { copiedText, copyToClipboard } = useCopyToClipboard()
  const guide = getManualGuide(props.app)
  const instructions = buildAgentInstructions({
    app: props.app,
    serverAddress: props.serverAddress,
    models: props.models,
  })
  const copied = copiedText === instructions
  const CopyIcon = copied ? Check : Copy

  return (
    <section className='space-y-4'>
      <h3 className='text-muted-foreground before:bg-border after:bg-border flex items-center gap-4 text-sm before:h-px before:flex-1 after:h-px after:flex-1'>
        {t('Other ways to connect')}
      </h3>
      <div className='grid grid-cols-[minmax(0,1fr)_minmax(6.25rem,38%)] items-center gap-x-3 gap-y-4 sm:grid-cols-[auto_minmax(0,1fr)_minmax(7.25rem,auto)]'>
        <BookOpen aria-hidden className='hidden size-5 sm:block' />
        <div>
          <h4 className='font-semibold'>{t('Manual configuration')}</h4>
          <p className='text-muted-foreground mt-0.5 text-xs sm:text-sm'>
            {guide.startsWith('/docs/tools/')
              ? t('Follow the guide to set up {{client}} locally.', {
                  client: CC_SWITCH_APPS[props.app].label,
                })
              : t('General setup guide')}
          </p>
        </div>
        <a
          data-slot='button'
          href={guide}
          target='_blank'
          rel='noopener noreferrer'
          className={buttonVariants({
            variant: 'outline',
            className: 'bg-popover h-auto min-h-9 px-2 whitespace-normal',
          })}
        >
          {t('View guide')}
          <ArrowUpRight aria-hidden />
        </a>

        <Bot aria-hidden className='hidden size-5 sm:block' />
        <div>
          <h4 className='font-semibold'>{t('Set up with an Agent')}</h4>
          <p className='text-muted-foreground mt-0.5 text-xs sm:text-sm'>
            {t(
              'Paste these instructions into your Agent. Your API key is excluded.'
            )}
          </p>
        </div>
        <Button
          variant='outline'
          className='bg-popover h-auto min-h-9 px-2 whitespace-normal'
          disabled={!props.serverAddress}
          onClick={() => {
            if (props.validateModel()) void copyToClipboard(instructions)
          }}
        >
          <CopyIcon aria-hidden />
          {copied ? t('Copied') : t('Copy instructions')}
        </Button>
      </div>
    </section>
  )
}
