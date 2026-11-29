import { describe, expect, it } from 'vitest'
import type { Group, UserSubscription } from '@/types'
import { hasSubscriptionTokenLimits, normalizeSubscriptionTokenLimit, subscriptionTokenUsageRows } from '../subscriptionTokenQuota'

describe('subscription token quotas', () => {
  it('normalizes empty and zero limits without losing integer precision', () => {
    for (const value of [null, undefined, '', 0, '0']) {
      expect(normalizeSubscriptionTokenLimit(value)).toBeNull()
    }
    expect(normalizeSubscriptionTokenLimit('1000000')).toBe(1000000)
    expect(normalizeSubscriptionTokenLimit(Number.MAX_SAFE_INTEGER)).toBe(Number.MAX_SAFE_INTEGER)
    for (const value of [-1, 0.5, NaN, Infinity, 'invalid', Number.MAX_SAFE_INTEGER + 1]) {
      expect(() => normalizeSubscriptionTokenLimit(value)).toThrow()
    }
  })

  it('recognizes token-only quotas and displays actual overage with a capped bar', () => {
    const group = { daily_token_limit: 100, weekly_token_limit: 1000, monthly_token_limit: null } as Group
    expect(hasSubscriptionTokenLimits(group)).toBe(true)
    expect(hasSubscriptionTokenLimits(undefined)).toBe(false)
    expect(hasSubscriptionTokenLimits({ daily_token_limit: 0 } as Group)).toBe(false)
    const sub = { group, daily_token_usage: 120, weekly_token_usage: 300 } as UserSubscription
    expect(subscriptionTokenUsageRows(sub)).toEqual([
      { key: 'daily', used: 120, limit: 100, percentage: 100 },
      { key: 'weekly', used: 300, limit: 1000, percentage: 30 }
    ])
  })
})
