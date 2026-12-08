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
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react'

import { getCookie, setCookie } from '@/lib/cookies'
import type { ThemeMode } from '@/lib/theme-customization'

type ResolvedTheme = Exclude<ThemeMode, 'system'>

const THEME_COOKIE = 'vite-ui-theme'

type ThemeProviderState = {
  theme: ThemeMode
  resolvedTheme: ResolvedTheme
  setTheme: (mode: ThemeMode) => void
}

function getInitialResolvedTheme(mode: ThemeMode): ResolvedTheme {
  if (typeof document === 'undefined') {
    return mode === 'dark' ? 'dark' : 'light'
  }
  return document.documentElement.classList.contains('dark') ? 'dark' : 'light'
}

const ThemeContext = createContext<ThemeProviderState>({
  theme: 'system',
  resolvedTheme: 'light',
  setTheme: () => {},
})

export function ThemeProvider(props: {
  children: React.ReactNode
  mode: ThemeMode
}) {
  const [preferredMode, setPreferredMode] = useState<ThemeMode | undefined>(
    () => {
      const stored = getCookie(THEME_COOKIE)
      return stored === 'light' || stored === 'dark' || stored === 'system'
        ? stored
        : undefined
    }
  )
  const mode = preferredMode ?? props.mode
  const [resolvedTheme, setResolvedTheme] = useState(() =>
    getInitialResolvedTheme(mode)
  )
  const setTheme = useCallback((value: ThemeMode) => {
    setCookie(THEME_COOKIE, value, 365 * 24 * 60 * 60)
    setPreferredMode(value)
  }, [])

  useEffect(() => {
    const root = document.documentElement
    const mediaQuery = window.matchMedia('(prefers-color-scheme: dark)')

    const applyTheme = () => {
      let nextResolvedTheme: ResolvedTheme
      if (mode === 'system') {
        nextResolvedTheme = mediaQuery.matches ? 'dark' : 'light'
      } else {
        nextResolvedTheme = mode
      }
      root.dataset.themeMode = mode
      root.classList.remove('light', 'dark')
      root.classList.add(nextResolvedTheme)
      setResolvedTheme(nextResolvedTheme)

      const metaThemeColor = document.querySelector("meta[name='theme-color']")
      metaThemeColor?.setAttribute(
        'content',
        nextResolvedTheme === 'dark' ? '#020817' : '#fff'
      )
    }

    applyTheme()
    if (mode !== 'system') return

    mediaQuery.addEventListener('change', applyTheme)
    return () => mediaQuery.removeEventListener('change', applyTheme)
  }, [mode])

  const contextValue = useMemo(
    () => ({ theme: mode, resolvedTheme, setTheme }),
    [mode, resolvedTheme, setTheme]
  )

  return <ThemeContext value={contextValue}>{props.children}</ThemeContext>
}

// eslint-disable-next-line react-refresh/only-export-components
export const useTheme = () => useContext(ThemeContext)
