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
import type { GroupStatusMonitor } from '../types'

type TestGroup = Pick<GroupStatusMonitor, 'id' | 'test_model' | 'test_models'>

export function groupTestModelKey(userId: number, monitorId: number) {
  return `group-test-model:${userId}:${monitorId}`
}

export function resolveGroupTestModel(
  monitor: TestGroup,
  saved: string | null
) {
  return saved && monitor.test_models.includes(saved)
    ? saved
    : monitor.test_model
}
