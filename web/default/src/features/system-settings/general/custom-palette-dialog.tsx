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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  CUSTOM_COLOR_KEYS,
  type CustomColors,
  type CustomPalette,
} from '@/lib/theme-customization'

const colorLabels: Record<keyof CustomPalette, string> = {
  primary: 'Primary',
  secondary: 'Secondary',
  background: 'Page background',
  foreground: 'Body text',
  border: 'Border',
  success: 'Successful',
  warning: 'Warning',
  destructive: 'Danger',
  info: 'Information',
}

const hexColor = /^#[0-9a-f]{6}$/i
const modes = ['light', 'dark'] as const

type CustomPaletteDialogProps = {
  colors: CustomColors
  onClose: () => void
  onApply: (colors: CustomColors) => void
}

export function CustomPaletteDialog(props: CustomPaletteDialogProps) {
  const { t } = useTranslation()

  const [draft, setDraft] = useState(props.colors)
  const valid = modes.every((mode) =>
    CUSTOM_COLOR_KEYS.every((key) => hexColor.test(draft[mode][key]))
  )

  function setColor(
    mode: keyof CustomColors,
    key: keyof CustomPalette,
    value: string
  ) {
    setDraft((current) => ({
      ...current,
      [mode]: { ...current[mode], [key]: value },
    }))
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={t('Custom color scheme')}
      description={t(
        'Apply the colors, then save System Information to publish.'
      )}
      footer={
        <>
          <Button type='button' variant='outline' onClick={props.onClose}>
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            disabled={!valid}
            onClick={() => props.onApply(draft)}
          >
            {t('Apply colors')}
          </Button>
        </>
      }
    >
      <Tabs defaultValue='light'>
        <TabsList aria-label={t('Color mode')}>
          <TabsTrigger value='light'>{t('Light colors')}</TabsTrigger>
          <TabsTrigger value='dark'>{t('Dark colors')}</TabsTrigger>
        </TabsList>
        {modes.map((mode) => {
          const palette = draft[mode]
          return (
            <TabsContent key={mode} value={mode} className='space-y-4 pt-2'>
              <div
                className='flex items-center justify-between gap-4 rounded-md border px-4 py-3'
                style={{
                  backgroundColor: palette.background,
                  color: palette.foreground,
                  borderColor: palette.border,
                }}
              >
                <span className='text-sm font-medium'>
                  {t('Color preview')}
                </span>
                <span className='flex gap-1.5' aria-hidden='true'>
                  {(
                    [
                      'primary',
                      'secondary',
                      'success',
                      'warning',
                      'destructive',
                      'info',
                    ] as const
                  ).map((key) => (
                    <span
                      key={key}
                      className='size-4 rounded-full'
                      style={{ backgroundColor: palette[key] }}
                    />
                  ))}
                </span>
              </div>
              <div className='grid grid-cols-2 gap-x-4 gap-y-3 sm:grid-cols-3'>
                {CUSTOM_COLOR_KEYS.map((key) => {
                  const value = palette[key]
                  const label = t(colorLabels[key])
                  const invalid = !hexColor.test(value)
                  const id = `custom-palette-${mode}-${key}`
                  return (
                    <div key={key} className='min-w-0 space-y-1.5'>
                      <label htmlFor={id} className='text-sm font-medium'>
                        {label}
                      </label>
                      <div className='flex items-center gap-1.5'>
                        <input
                          type='color'
                          aria-label={t('Select {{name}}', { name: label })}
                          className='border-input size-8 shrink-0 cursor-pointer rounded-md border bg-transparent p-0.5'
                          value={invalid ? props.colors[mode][key] : value}
                          onChange={(event) =>
                            setColor(mode, key, event.target.value)
                          }
                        />
                        <Input
                          id={id}
                          className='min-w-0 font-mono text-xs'
                          aria-invalid={invalid}
                          aria-describedby={invalid ? `${id}-error` : undefined}
                          value={value}
                          maxLength={7}
                          spellCheck={false}
                          onChange={(event) =>
                            setColor(mode, key, event.target.value)
                          }
                        />
                      </div>
                      {invalid && (
                        <p
                          id={`${id}-error`}
                          className='text-destructive text-xs'
                        >
                          {t('Use #RRGGBB format')}
                        </p>
                      )}
                    </div>
                  )
                })}
              </div>
            </TabsContent>
          )
        })}
      </Tabs>
    </Dialog>
  )
}
