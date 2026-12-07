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
import { useState, type FormEvent } from 'react'

import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from '@/components/ui/input-group'

import { maxPublicSiteFilePriority } from './public-site-files-api'

type PublicSiteFilePriorityInputProps = {
  name: string
  priority: number
  disabled: boolean
  onSave: (priority: number) => void
}

export function PublicSiteFilePriorityInput(
  props: PublicSiteFilePriorityInputProps
) {
  const saved = String(props.priority)
  const [draft, setDraft] = useState(saved)

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const priority = Number(draft)
    if (priority === props.priority) {
      setDraft(saved)
      return
    }
    props.onSave(priority)
  }

  return (
    <form className='w-36' onSubmit={submit}>
      <InputGroup>
        <InputGroupInput
          aria-label={`${props.name} 的优先级`}
          className='tabular-nums'
          type='number'
          min={0}
          max={maxPublicSiteFilePriority}
          step={1}
          required
          disabled={props.disabled}
          value={draft}
          onChange={(event) => setDraft(event.currentTarget.value)}
          onKeyDown={(event) => {
            if (event.key === 'Escape') setDraft(saved)
          }}
        />
        {draft !== saved && (
          <InputGroupAddon align='inline-end'>
            <InputGroupButton
              type='submit'
              aria-label={`保存 ${props.name} 的优先级`}
              disabled={props.disabled}
            >
              保存
            </InputGroupButton>
          </InputGroupAddon>
        )}
      </InputGroup>
    </form>
  )
}
