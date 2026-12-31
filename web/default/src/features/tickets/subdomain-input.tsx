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
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from '@/components/ui/input-group'
import { Label } from '@/components/ui/label'

export function SubdomainInput(props: {
  label: string
  value: string
  suffix: string
  disabled: boolean
  onChange: (value: string) => void
}) {
  const { t } = useTranslation()
  const id = useId()
  return (
    <div className='space-y-2'>
      <Label htmlFor={id}>{props.label}</Label>
      <InputGroup>
        <InputGroupInput
          id={id}
          required
          maxLength={63}
          autoCapitalize='none'
          autoComplete='off'
          spellCheck={false}
          placeholder={t('Enter subdomain, e.g. a')}
          value={props.value}
          disabled={props.disabled}
          onChange={(event) => props.onChange(event.target.value.toLowerCase())}
        />
        {props.suffix && (
          <InputGroupAddon align='inline-end' className='max-w-1/2'>
            <InputGroupText className='block truncate' title={props.suffix}>
              .{props.suffix}
            </InputGroupText>
          </InputGroupAddon>
        )}
      </InputGroup>
    </div>
  )
}
