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
import { api } from '@/lib/api'

export type Ticket = {
  id: number
  version: number
  username: string
  user_id: number
  ip: string
  email: string
  submitted_at: number
  window_minutes: number
  previous_at: number
  amount: number
  status: 'pending' | 'approved' | 'rejected'
  reviewer_id: number
  reviewed_at: number
  reason: string
}

export type Decision = 'approved' | 'rejected'

type TicketPage = { items: Ticket[]; total: number }
type TicketResponse = { pending: number; records: TicketPage }
type Result<T> = { success: boolean; data: T; message: string }

export async function fetchTickets(
  params: Record<string, string | number | boolean>
) {
  const { data } = await api.get<Result<TicketResponse>>('/api/admin/tickets', {
    params,
  })
  if (!data.success) throw new Error(data.message)
  return data.data
}

export async function reviewTickets(
  tickets: Ticket[],
  decision: Decision,
  reason: string
) {
  const results = []
  for (const ticket of tickets) {
    try {
      const { data } = await api.post<Result<{ id: number }>>(
        `/api/admin/tickets/${ticket.id}/decision`,
        { decision, reason, version: ticket.version },
        { skipBusinessError: true, skipErrorHandler: true }
      )
      results.push({
        id: ticket.id,
        success: data.success,
        message: data.message,
      })
    } catch {
      results.push({ id: ticket.id, success: false, message: '' })
    }
  }
  return results
}
