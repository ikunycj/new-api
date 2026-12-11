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
export function sortModelsByRank<T>(
  models: readonly T[],
  rankedModelOrder: readonly string[],
  modelName: (model: T) => string
): T[] {
  const ranks = new Map(rankedModelOrder.map((name, index) => [name, index]))
  return [...models].sort((a, b) => {
    const left = modelName(a)
    const right = modelName(b)
    const leftRank = ranks.get(left) ?? rankedModelOrder.length
    const rightRank = ranks.get(right) ?? rankedModelOrder.length
    return leftRank - rightRank || left.localeCompare(right)
  })
}
