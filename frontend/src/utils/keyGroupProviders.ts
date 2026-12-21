import type { Group, GroupPlatform } from '@/types'

const PLATFORM_KEY_GROUP_PROVIDERS = ['anthropic', 'openai', 'domestic', 'other'] as const

type PlatformKeyGroupProvider = (typeof PLATFORM_KEY_GROUP_PROVIDERS)[number]
export const KEY_GROUP_PROVIDERS = [...PLATFORM_KEY_GROUP_PROVIDERS, 'video'] as const
export type KeyGroupProvider = (typeof KEY_GROUP_PROVIDERS)[number]

// Classify by the configured upstream platform, never by a group's display name.
const PROVIDER_BY_PLATFORM: Record<Exclude<GroupPlatform, 'muse'>, PlatformKeyGroupProvider> = {
  anthropic: 'anthropic',
  openai: 'openai',
  kimi: 'domestic',
  zhipu: 'domestic',
  deepseek: 'domestic',
  minimax: 'domestic',
  gemini: 'other',
  grok: 'other',
  antigravity: 'other',
  composite: 'other'
}

export function matchesKeyGroupProvider(
  group: Pick<Group, 'platform' | 'allow_image_generation'>,
  provider: KeyGroupProvider
): boolean {
  if (group.platform === 'muse') return provider === 'video'
  if (provider === 'video') {
    // The Grok video creation route uses the group's media generation permission.
    return group.platform === 'grok' && group.allow_image_generation
  }
  return (PROVIDER_BY_PLATFORM[group.platform] ?? 'other') === provider
}

// Collections use representative provider marks rather than an invented brand logo.
export const KEY_GROUP_PROVIDER_ICONS: Record<KeyGroupProvider, GroupPlatform[]> = {
  anthropic: ['anthropic'],
  openai: ['openai'],
  domestic: ['deepseek', 'kimi'],
  other: ['gemini', 'grok'],
  video: []
}
