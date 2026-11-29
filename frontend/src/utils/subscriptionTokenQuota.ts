import type { Group, UserSubscription } from '@/types'

export const subscriptionTokenWindows = [
  { key: 'daily', limit: 'daily_token_limit', usage: 'daily_token_usage' },
  { key: 'weekly', limit: 'weekly_token_limit', usage: 'weekly_token_usage' },
  { key: 'monthly', limit: 'monthly_token_limit', usage: 'monthly_token_usage' }
] as const

export function normalizeSubscriptionTokenLimit(value: number | string | null | undefined): number | null {
  if (value === null || value === undefined || value === '') return null
  const parsed = Number(value)
  if (!Number.isSafeInteger(parsed) || parsed < 0) throw new Error('Invalid token limit')
  return parsed > 0 ? parsed : null
}

export function hasSubscriptionTokenLimits(group: Group | undefined): boolean {
  return subscriptionTokenWindows.some(window => (group?.[window.limit] ?? 0) > 0)
}

export function subscriptionTokenUsageRows(subscription: UserSubscription) {
  return subscriptionTokenWindows.flatMap(window => {
    const limit = subscription.group?.[window.limit] ?? 0
    if (limit <= 0) return []
    const used = subscription[window.usage] ?? 0
    return [{ key: window.key, used, limit, percentage: Math.min(100, used / limit * 100) }]
  })
}
