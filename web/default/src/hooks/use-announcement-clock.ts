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
import { useEffect, useState } from 'react'

export function useAnnouncementClock(
  announcements: ReadonlyArray<{ publishDate?: string; expiresAt?: string }>
) {
  const [tick, setTick] = useState(0)
  const now = Date.now()
  let nextChange = Infinity
  for (const { publishDate, expiresAt } of announcements) {
    for (const date of [publishDate, expiresAt]) {
      if (!date) continue
      const time = Date.parse(date)
      if (time > now && time < nextChange) nextChange = time
    }
  }

  useEffect(() => {
    if (!Number.isFinite(nextChange)) return
    const timer = window.setTimeout(
      () => setTick((previous) => previous + 1),
      Math.max(0, Math.min(nextChange - Date.now(), 2_147_483_647))
    )
    return () => window.clearTimeout(timer)
  }, [nextChange, tick])

  return now
}
