import type { QueryClient } from '@tanstack/react-query'

// The overview owns the revision. Its new query key replaces all dependent charts.
export function usageChartData<T>(
  client: QueryClient,
  response: {
    success: boolean
    code?: string
    message?: string
    data?: T[]
  },
  fallback: string
): T[] {
  if (response.code === 'usage_revision_changed') {
    void client.invalidateQueries(
      { queryKey: ['admin-console-stats'] },
      { cancelRefetch: false }
    )
  }
  if (!response.success || !response.data) {
    throw new Error(response.message || fallback)
  }
  return response.data
}
