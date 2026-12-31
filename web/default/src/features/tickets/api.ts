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

type TicketFields = {
  id: number
  version: number
  username: string
  user_id: number
  ip: string
  email: string
  submitted_at: number
  status: 'pending' | 'approved' | 'rejected'
  reviewer_id: number
  reviewed_at: number
  reason: string
  can_revoke: boolean
}

export type TrialTicket = TicketFields & {
  type: 'trial_quota'
  details: { amount: number; previous_at: number; window_minutes: number }
}

export type Ticket =
  | TrialTicket
  | (TicketFields & {
      type: 'agent_application'
      details: {
        previous_domain: string | null
        subdomain: string
        approved_domain: string
      }
    })

export type Decision = 'approved' | 'rejected'

type TicketPage = { items: Ticket[]; total: number }
type TicketResponse = {
  pending: number
  records: TicketPage
  domain_suffix: string
}
type Result<T> = { success: boolean; data: T; message: string }

type AgentApplication = Pick<TicketFields, 'id' | 'status' | 'reason'> & {
  subdomain: string
  approved_domain: string
}

export type AgentApplicationState = {
  role: number
  domain: string
  domain_suffix: string
  application: AgentApplication | null
}

const agentPath = '/api/user/agent-application'

export async function getAgentApplication() {
  const { data } = await api.get<Result<AgentApplicationState>>(agentPath)
  if (!data.success) throw new Error(data.message)
  return data.data
}

export async function checkAgentSubdomain(subdomain: string) {
  const { data } = await api.get<Result<{ available: boolean }>>(
    `${agentPath}/check`,
    { params: { subdomain }, skipBusinessError: true }
  )
  if (!data.success) throw new Error(data.message)
  return data.data.available
}

export async function submitAgentApplication(subdomain: string) {
  const { data } = await api.post<Result<AgentApplication>>(
    agentPath,
    { subdomain },
    { skipBusinessError: true }
  )
  if (!data.success) throw new Error(data.message)
  return data.data
}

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
  reason: string,
  subdomain?: string
) {
  const results = []
  for (const ticket of tickets) {
    try {
      const { data } = await api.post<Result<{ id: number }>>(
        `/api/admin/tickets/${ticket.id}/decision`,
        {
          type: ticket.type,
          decision,
          reason,
          version: ticket.version,
          subdomain,
        },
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

export async function revokeTicket(ticket: Ticket) {
  const { data } = await api.post<Result<{ id: number }>>(
    `/api/admin/tickets/${ticket.id}/revoke`,
    { type: ticket.type, version: ticket.version },
    { skipBusinessError: true }
  )
  if (!data.success) throw new Error(data.message)
  return data.data
}
