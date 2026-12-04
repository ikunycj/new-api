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
import {
  mkdtemp,
  mkdir,
  readFile,
  readdir,
  rm,
  writeFile,
} from 'node:fs/promises'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { pathToFileURL } from 'node:url'

const LANGUAGES = ['en', 'zhCN', 'zhTW', 'fr', 'ja', 'ru', 'vi'] as const

const projectRoot = path.resolve(import.meta.dir, '..')
const distRoot = path.join(projectRoot, 'dist')
const tempRoot = await mkdtemp(path.join(tmpdir(), 'new-api-prerender-'))

const memoryStorage = new Map<string, string>()
globalThis.localStorage = {
  clear: () => memoryStorage.clear(),
  getItem: (key) => memoryStorage.get(key) ?? null,
  key: (index) => [...memoryStorage.keys()][index] ?? null,
  get length() {
    return memoryStorage.size
  },
  removeItem: (key) => memoryStorage.delete(key),
  setItem: (key, value) => memoryStorage.set(key, value),
}

try {
  const build = await Bun.build({
    entrypoints: [path.join(projectRoot, 'src/entry-prerender.tsx')],
    outdir: tempRoot,
    target: 'bun',
    format: 'esm',
    minify: false,
    define: {
      'import.meta.env.DEV': 'false',
      'import.meta.env.MODE': '"production"',
      'import.meta.env.PROD': 'true',
      'import.meta.env.SSR': 'true',
    },
  })
  if (!build.success) {
    throw new Error(build.logs.map((log) => log.message).join('\n'))
  }

  const entry = build.outputs.find((output) => output.kind === 'entry-point')
  if (!entry) throw new Error('Prerender entry bundle was not generated')

  const renderer = (await import(
    `${pathToFileURL(entry.path).href}?v=${Date.now()}`
  )) as {
    renderHome: (locale: string) => Promise<string>
  }
  const indexTemplate = await readFile(
    path.join(distRoot, 'index.html'),
    'utf8'
  )
  const imageFiles = await readdir(path.join(distRoot, 'static/image'))
  const posterFile = imageFiles.find((file) =>
    file.startsWith('alltokenapi-smooth-ribbon-poster.')
  )
  if (!posterFile) throw new Error('Hero ribbon poster was not emitted')
  const posterUrl = `/static/image/${posterFile}`

  await rm(path.join(distRoot, 'prerender'), { recursive: true, force: true })
  for (const language of LANGUAGES) {
    const markup = (await renderer.renderHome(language)).replaceAll(
      '__NEW_API_RIBBON_POSTER__',
      posterUrl
    )
    const html = indexTemplate
      .replace('<html lang="en">', `<html lang="${language}">`)
      .replace(
        '<div id="root" translate="no" class="notranslate"></div>',
        `<div id="root" translate="no" class="notranslate" data-prerendered="true">${markup}</div>`
      )
    const outputPath = path.join(distRoot, 'prerender', language, 'home.html')
    await mkdir(path.dirname(outputPath), { recursive: true })
    await writeFile(outputPath, html)
  }
} finally {
  await rm(tempRoot, { recursive: true, force: true })
}
