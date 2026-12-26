import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import SubscriptionImageUsage from '../SubscriptionImageUsage.vue'
import imageSubscription from '@/i18n/locales/zh/imageSubscription'
import type { UserSubscription } from '@/types'

describe('SubscriptionImageUsage', () => {
  const render = (used: number) => mount(SubscriptionImageUsage, {
    props: { subscription: { image_limit: 1000, image_usage: used } as UserSubscription },
    global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { imageSubscription } } })] },
  })
  it('shows total, used and remaining images', () => {
    const wrapper = render(25)
    expect(wrapper.text()).toContain('总计 1,000 张')
    expect(wrapper.text()).toContain('已用 25 张')
    expect(wrapper.text()).toContain('剩余 975 张')
    expect(wrapper.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('25')
  })
  it('shows exhaustion and never displays negative remaining credits', () => {
    const wrapper = render(1001)
    expect(wrapper.text()).toContain('剩余 0 张')
    expect(wrapper.text()).toContain('图片张数已用完')
  })
})
