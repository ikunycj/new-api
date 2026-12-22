/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'

import type { ThemeCustomization } from '@/lib/theme-customization'

import {
  ContentLayoutConfig,
  DirConfig,
  FontConfig,
  LayoutConfig,
  PresetConfig,
  RadiusConfig,
  ScaleConfig,
  SidebarConfig,
} from './site-theme-controls'

type SiteThemeCustomizationSectionProps = {
  theme: ThemeCustomization
  defaults: ThemeCustomization
  disabled: boolean
  domain?: string
  onChange: (theme: ThemeCustomization) => void
}

export function SiteThemeCustomizationSection({
  theme,
  defaults,
  disabled,
  domain,
  onChange,
}: SiteThemeCustomizationSectionProps) {
  const { t } = useTranslation()

  function updateTheme<K extends keyof ThemeCustomization>(
    key: K,
    value: ThemeCustomization[K]
  ) {
    onChange({ ...theme, [key]: value })
  }

  return (
    <section
      aria-labelledby='site-theme-heading'
      className='flex flex-col gap-4'
    >
      <h3 id='site-theme-heading' className='text-base font-semibold'>
        {t('Theme Settings')}
      </h3>
      {domain === undefined && (
        <p className='text-muted-foreground text-sm'>
          {t('Applies to all users once saved.')}
        </p>
      )}
      <fieldset className='flex min-w-0 flex-col gap-6' disabled={disabled}>
        <PresetConfig
          value={theme.preset}
          defaultValue={defaults.preset}
          disabled={disabled}
          onChange={(value) => updateTheme('preset', value)}
          customColors={theme.customColors}
          onApplyCustom={(colors) => {
            onChange({ ...theme, customColors: colors, preset: 'custom' })
          }}
        />
        <FontConfig
          value={theme.font}
          defaultValue={defaults.font}
          preset={theme.preset}
          disabled={disabled}
          onChange={(value) => updateTheme('font', value)}
        />
        <RadiusConfig
          value={theme.radius}
          defaultValue={defaults.radius}
          disabled={disabled}
          onChange={(value) => updateTheme('radius', value)}
        />
        <ScaleConfig
          value={theme.scale}
          defaultValue={defaults.scale}
          disabled={disabled}
          onChange={(value) => updateTheme('scale', value)}
        />
        <ContentLayoutConfig
          value={theme.contentLayout}
          defaultValue={defaults.contentLayout}
          disabled={disabled}
          onChange={(value) => updateTheme('contentLayout', value)}
        />
        <SidebarConfig
          value={theme.sidebar}
          defaultValue={defaults.sidebar}
          disabled={disabled}
          onChange={(value) => updateTheme('sidebar', value)}
        />
        <LayoutConfig
          value={theme.layout}
          defaultValue={defaults.layout}
          disabled={disabled}
          onChange={(value) => updateTheme('layout', value)}
        />
        <DirConfig
          value={theme.direction}
          defaultValue={defaults.direction}
          disabled={disabled}
          onChange={(value) => updateTheme('direction', value)}
        />
      </fieldset>
    </section>
  )
}
