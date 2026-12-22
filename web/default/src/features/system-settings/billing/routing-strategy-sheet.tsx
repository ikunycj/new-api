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
import { useTranslation } from 'react-i18next'

import {
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Separator } from '@/components/ui/separator'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'

import {
  STRATEGY_LIMIT_FIELDS,
  type StrategyDraft,
} from '../models/routing-strategy-utils'
import {
  STRATEGY_WEIGHT_FIELDS,
  strategyWeightPercentages,
  validMultiplierBounds,
  validStrategyLimit,
} from '../models/routing-strategy-weights'

export function RoutingStrategySheet({
  strategy,
  duplicate,
  isSaving,
  error,
  onChange,
  onClose,
  onSave,
}: {
  strategy: StrategyDraft
  duplicate: boolean
  isSaving: boolean
  error?: string
  onChange: (draft: StrategyDraft) => void
  onClose: () => void
  onSave: () => void
}) {
  const { t } = useTranslation()

  const percentages = strategyWeightPercentages(strategy)
  const validRange = validMultiplierBounds(
    strategy.minMultiplier,
    strategy.maxMultiplier
  )
  const validLimits = {
    minMultiplier: validRange,
    maxMultiplier: validRange,
    minDailyCacheHitRate: validStrategyLimit(
      strategy.minDailyCacheHitRate,
      100
    ),
    maxRecentTestTTFTMs: validStrategyLimit(strategy.maxRecentTestTTFTMs),
  }
  const invalidName = !strategy.name.trim() || duplicate
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !isSaving) onClose()
      }}
    >
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('sm:max-w-lg')}
      >
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>
            {strategy.id ? t('Edit strategy') : t('Add strategy')}
          </SheetTitle>
          <SheetDescription>
            {t('Changes apply to all groups using this strategy.')}
          </SheetDescription>
        </SheetHeader>
        <div inert={isSaving} className={sideDrawerFormClassName('gap-5')}>
          <div className='space-y-2'>
            <Label htmlFor='strategy-name'>{t('Strategy name')}</Label>
            <Input
              id='strategy-name'
              value={strategy.name}
              aria-invalid={invalidName}
              onChange={(event) =>
                onChange({ ...strategy, name: event.target.value })
              }
            />
            {invalidName && (
              <p className='text-destructive text-xs'>
                {t('Enter a unique, nonempty strategy name.')}
              </p>
            )}
          </div>
          <div className='grid gap-3 min-[400px]:grid-cols-2'>
            {STRATEGY_LIMIT_FIELDS.map(([label, field, unit]) => (
              <div key={field} className='space-y-2'>
                <Label htmlFor={field}>
                  {t(label)}
                  {unit && ` (${unit})`}
                </Label>
                <Input
                  id={field}
                  type='number'
                  min={0}
                  max={field === 'minDailyCacheHitRate' ? 100 : undefined}
                  step='any'
                  placeholder={t('No limit')}
                  value={strategy[field]}
                  aria-invalid={!validLimits[field]}
                  onChange={(event) =>
                    onChange({ ...strategy, [field]: event.target.value })
                  }
                />
              </div>
            ))}
            {!validRange && (
              <p className='text-destructive col-span-full text-xs'>
                {t(
                  'Multipliers must be nonnegative. The minimum cannot exceed the maximum.'
                )}
              </p>
            )}
            {!validLimits.minDailyCacheHitRate && (
              <p className='text-destructive col-span-full text-xs'>
                {t('The minimum cache hit rate must be between 0% and 100%.')}
              </p>
            )}
            {!validLimits.maxRecentTestTTFTMs && (
              <p className='text-destructive col-span-full text-xs'>
                {t('The maximum TTFT for the latest test must be nonnegative.')}
              </p>
            )}
            <p className='text-muted-foreground col-span-full text-xs leading-5'>
              {t(
                'Leave blank for no limit. The maximum multiplier does not apply to per-request channels. Daily cache hit and latest TTFT limits are skipped when data is unavailable.'
              )}
            </p>
          </div>
          <Separator />
          <div className='grid grid-cols-2 gap-4'>
            <h3 className='col-span-full text-sm font-semibold'>
              {t('Routing weights')}
            </h3>
            {STRATEGY_WEIGHT_FIELDS.map(([label, field], index) => (
              <div key={field} className='space-y-2'>
                <Label htmlFor={field}>
                  {t('{{label}} weight', { label: t(label) })}
                </Label>
                <Input
                  id={field}
                  type='number'
                  min={0}
                  step='any'
                  value={strategy[field]}
                  onChange={(event) =>
                    onChange({ ...strategy, [field]: event.target.value })
                  }
                />
                {percentages && (
                  <p className='text-muted-foreground text-xs'>
                    {t('Score share')} {Number(percentages[index].toFixed(2))}%
                  </p>
                )}
              </div>
            ))}
            {!percentages && (
              <p className='text-destructive col-span-full text-xs'>
                {t('Use nonnegative weights and set at least one above zero.')}
              </p>
            )}
          </div>
          {error && (
            <p className='text-destructive text-sm' role='alert'>
              {error}
            </p>
          )}
        </div>
        <SheetFooter className={sideDrawerFooterClassName()}>
          <Button
            type='button'
            variant='outline'
            disabled={isSaving}
            onClick={onClose}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            disabled={
              isSaving ||
              invalidName ||
              !Object.values(validLimits).every(Boolean) ||
              !percentages
            }
            onClick={onSave}
          >
            {isSaving ? t('Saving…') : t('Save strategy')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
