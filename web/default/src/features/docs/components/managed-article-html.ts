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
import type { DocsTocItem } from './docs-shell'

export function formatManagedArticle(
  html: string,
  copyLabel: string
): { html: string; toc: DocsTocItem[] } {
  if (!html || typeof document === 'undefined') return { html, toc: [] }

  const template = document.createElement('template')
  template.innerHTML = html
  const toc = Array.from(
    template.content.querySelectorAll('h2[id], h3[id]'),
    (heading): DocsTocItem => ({
      id: heading.id,
      label: heading.textContent.trim(),
      level: heading.tagName === 'H2' ? 2 : 3,
    })
  )
  for (const pre of template.content.querySelectorAll('pre')) {
    const wrapper = document.createElement('div')
    wrapper.className = 'docs-code-block'
    pre.replaceWith(wrapper)

    const button = document.createElement('button')
    button.type = 'button'
    button.dataset.docCopy = 'true'
    button.textContent = copyLabel
    wrapper.append(button, pre)
  }
  return { html: template.innerHTML, toc }
}
