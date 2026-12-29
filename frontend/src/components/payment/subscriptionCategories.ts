import type { SubscriptionPlan } from '@/types/payment'
import type { GroupPlatform } from '@/types'

/** Legacy keys remain for old plans; new plans use their saved category text. */
export type SubscriptionCategoryKey = string

const LEGACY_CATEGORIES = [
  { key: 'gpt', label: 'GPT', platform: 'openai', sortOrder: 10 },
  { key: 'claude', label: 'Claude', platform: 'anthropic', sortOrder: 20 },
  { key: 'deepseek', label: 'DeepSeek', platform: 'deepseek', sortOrder: 30 },
  { key: 'other', label: '其他模型', platform: '', sortOrder: 1000 },
] as const

/** @deprecated Kept for callers that need the legacy category order. */
export const SUBSCRIPTION_CATEGORIES = LEGACY_CATEGORIES

function legacyCategory(platform?: string) {
  return LEGACY_CATEGORIES.find(category => category.platform === platform)?.key ?? 'other'
}

function categoryKey(raw: string): string {
  const normalized = raw.trim().toLowerCase().replace(/[^\p{L}\p{N}]+/gu, '-')
  return normalized.replace(/^-+|-+$/g, '') || 'other'
}

function categoryForPlan(plan: SubscriptionPlan): { key: string; label: string; platform: GroupPlatform | ''; sortOrder: number } {
  const saved = plan.category?.trim()
  if (saved) {
    const key = categoryKey(saved)
    const legacy = LEGACY_CATEGORIES.find(category => category.key === key)
    return {
      key,
      label: saved,
      platform: (plan.group_platform as GroupPlatform | undefined) || legacy?.platform || '',
      sortOrder: legacy?.sortOrder ?? 500,
    }
  }
  const key = legacyCategory(plan.group_platform)
  const legacy = LEGACY_CATEGORIES.find(category => category.key === key)!
  return { ...legacy }
}

export function subscriptionCategory(platform?: string): SubscriptionCategoryKey {
  return legacyCategory(platform)
}

export function groupSubscriptionPlans(plans: SubscriptionPlan[]) {
  const groups = new Map<string, ReturnType<typeof categoryForPlan> & { plans: SubscriptionPlan[]; firstIndex: number }>()
  plans.forEach((plan, index) => {
    const category = categoryForPlan(plan)
    const existing = groups.get(category.key)
    if (existing) {
      existing.plans.push(plan)
      if (!existing.platform && category.platform) existing.platform = category.platform
      return
    }
    groups.set(category.key, { ...category, plans: [plan], firstIndex: index })
  })
  return [...groups.values()]
    .sort((a, b) => a.sortOrder - b.sortOrder || a.firstIndex - b.firstIndex)
    .map(({ firstIndex: _firstIndex, ...category }) => ({
      ...category,
      plans: category.plans.slice().sort((a, b) => a.sort_order - b.sort_order || a.id - b.id),
    }))
}
