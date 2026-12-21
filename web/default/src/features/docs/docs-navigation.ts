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
import type { DocsNavigationSection } from './components/docs-shell'
import type { PublicDocument } from './public-documents'

export function getDocumentExtension(name: string): string {
  return name.match(/.(\.(?:md|markdown|html|txt|xml|json|ya?ml))$/i)?.[1] ?? ''
}

export function getDocumentTitle(name: string): string {
  return name.slice(0, name.length - getDocumentExtension(name).length)
}

export function buildDocsNavigation(
  documents: PublicDocument[],
  defaultCategory: string
): DocsNavigationSection[] {
  const categories = new Map<string, DocsNavigationSection>()
  for (const document of documents) {
    const label = document.category || defaultCategory
    let section = categories.get(label)
    if (!section) {
      section = { label, items: [] }
      categories.set(label, section)
    }
    section.items.push({
      label: getDocumentTitle(document.name),
      path: document.path,
    })
  }
  return [...categories.values()]
}
