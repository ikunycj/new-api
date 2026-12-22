/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the License,
or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { MultiSelect } from '@/components/multi-select'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { toIntlLocale } from '@/i18n/languages'

import {
  SettingsSwitchContent,
  SettingsSwitchRow,
} from '../components/settings-form-layout'
import {
  leaderboardErrorMessage,
  type useModelLeaderboardSettings,
} from './use-model-leaderboard-settings'

type ModelLeaderboardsSectionProps = {
  settings: ReturnType<typeof useModelLeaderboardSettings>
  isSaving: boolean
}

export function ModelLeaderboardsSection(props: ModelLeaderboardsSectionProps) {
  const { t, i18n } = useTranslation()

  const id = useId()
  const { query, sync, enabled, recommendedModels, setDraft } = props.settings
  const saved = query.data

  return (
    <section aria-labelledby={`${id}-title`} className='space-y-4'>
      <div className='flex flex-wrap items-baseline gap-x-3 gap-y-1'>
        <h3 id={`${id}-title`} className='text-sm font-semibold'>
          {t('Model rankings')}
        </h3>
        <a
          className='text-muted-foreground hover:text-foreground text-xs underline underline-offset-4'
          href='https://aihot.news/leaderboard'
          target='_blank'
          rel='noreferrer'
        >
          {t('AIHOT model rankings')}
        </a>
      </div>

      {query.isPending && (
        <p role='status' className='text-muted-foreground text-sm'>
          {t('Loading model rankings…')}
        </p>
      )}
      {query.isError && (
        <div className='flex items-center gap-3'>
          <p role='alert' className='text-destructive text-sm'>
            {leaderboardErrorMessage(
              query.error,
              t('Failed to load model rankings')
            )}
          </p>
          <Button
            variant='outline'
            size='sm'
            onClick={() => void query.refetch()}
          >
            {t('Retry')}
          </Button>
        </div>
      )}

      {saved && enabled !== undefined && (
        <>
          <SettingsSwitchRow>
            <SettingsSwitchContent>
              <Label htmlFor={`${id}-schedule`}>{t('Scheduled sync')}</Label>
              <p
                id={`${id}-schedule-hint`}
                className='text-muted-foreground text-xs'
              >
                {t(
                  'Sync the AIHOT overall, coding, research, office and knowledge rankings daily at 04:00 Beijing time.'
                )}
              </p>
            </SettingsSwitchContent>
            <Switch
              id={`${id}-schedule`}
              aria-describedby={`${id}-schedule-hint`}
              checked={enabled}
              disabled={props.isSaving}
              onCheckedChange={(checked) =>
                setDraft((current) => ({ ...current, enabled: checked }))
              }
            />
          </SettingsSwitchRow>

          <div className='flex flex-wrap items-center gap-2'>
            <Button
              variant='outline'
              disabled={sync.isPending}
              onClick={() => sync.mutate()}
            >
              {sync.isPending ? t('Syncing…') : t('Sync Now')}
            </Button>
            <p role='status' className='text-muted-foreground text-xs'>
              {saved.updated_at
                ? t('Last synced at {{time}} (Beijing time)', {
                    time: new Date(saved.updated_at).toLocaleString(
                      toIntlLocale(i18n.resolvedLanguage) ?? 'en',
                      {
                        timeZone: 'Asia/Shanghai',
                        dateStyle: 'medium',
                        timeStyle: 'short',
                      }
                    ),
                  })
                : t('Never synced')}
            </p>
          </div>
          {sync.isError && (
            <p role='alert' className='text-destructive text-sm'>
              {leaderboardErrorMessage(
                sync.error,
                t('Failed to sync rankings')
              )}
            </p>
          )}

          <div className='space-y-2 border-t pt-4'>
            <Label
              htmlFor={`${id}-recommended-models`}
              className='font-semibold'
            >
              {t('Recommended models')}
            </Label>
            <p
              id={`${id}-recommended-models-hint`}
              className='text-muted-foreground text-xs'
            >
              {t(
                'Enter a model ID and press Enter. Drag the handle or focus it and use the left and right arrows to reorder models. The catalog uses this order for best-value recommendations.'
              )}
            </p>
            <MultiSelect
              id={`${id}-recommended-models`}
              aria-describedby={`${id}-recommended-models-hint`}
              selected={recommendedModels}
              options={[]}
              onChange={(models) =>
                setDraft((current) => ({
                  ...current,
                  recommendedModels: models,
                }))
              }
              allowCreate
              placeholder={t('Enter a model ID')}
              createLabel='Add model "{{value}}"'
              emptyText={t('No recommended models')}
              reorderLabel={(label, position) =>
                t('Move {{model}}, position {{position}}', {
                  model: label,
                  position,
                })
              }
              disabled={props.isSaving}
            />
          </div>
        </>
      )}
    </section>
  )
}
