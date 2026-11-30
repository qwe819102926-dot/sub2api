import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import RechargeSubscriptionRewardCard from '../RechargeSubscriptionRewardCard.vue'
import messages from '@/i18n/locales/zh/rechargeSubscription'
import type { RechargeSubscriptionStatus } from '@/api/rechargeSubscriptionRewards'

const mocks = vi.hoisted(() => ({ status: vi.fn(), invalidate: vi.fn() }))
vi.mock('@/api/rechargeSubscriptionRewards', () => ({ rechargeSubscriptionRewardsAPI: mocks }))
vi.mock('@/stores/subscriptions', () => ({ useSubscriptionStore: () => ({ invalidateCache: mocks.invalidate }) }))

const sample: RechargeSubscriptionStatus = {
  campaign: { id: 1, title: '充值赠订阅', enabled: true, start_date: '2026-11-20', end_date: '2027-01-10', threshold: 10, currency: 'CNY', reward_group_id: 2, reward_days: 30 },
  total_recharged: 4, granted: false, subscription_id: null, granted_at: null,
  reward_group: { name: '活动订阅', daily_limit_usd: 2 }
}
function render() { return mount(RechargeSubscriptionRewardCard, { global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...messages, common: { refresh: '刷新', error: '错误' } } } })], stubs: { Icon: true, RouterLink: { template: '<a><slot /></a>' } } } }) }

describe('activity recharge subscription reward', () => {
  beforeEach(() => { vi.clearAllMocks(); mocks.status.mockResolvedValue({ data: { items: [{ ...sample }] } }) })
  it('shows the full activity dates and automatic activation rules with no claim button', async () => {
    const wrapper = render(); await flushPromises()
    expect(wrapper.text()).toContain('2026-11-20 至 2027-01-10')
    expect(wrapper.text()).toContain('同一活动每人只赠送一次，不按月重置')
    expect(wrapper.text()).toContain('每日 2 额度')
    expect(wrapper.text()).not.toContain('免费领取')
    expect(wrapper.find('[data-testid="reward-granted"]').exists()).toBe(false)
  })
  it('shows an automatically granted subscription and invalidates subscription cache once', async () => {
    mocks.status.mockResolvedValue({ data: { items: [{ ...sample, total_recharged: 10, granted: true, subscription_id: 7, granted_at: '2026-11-30T10:00:00Z' }] } })
    const wrapper = render(); await flushPromises()
    expect(wrapper.text()).toContain('订阅已自动开通')
    expect(wrapper.text()).toContain('查看我的订阅')
    expect(mocks.invalidate).toHaveBeenCalledOnce()
    await wrapper.get('button').trigger('click'); await flushPromises()
    expect(mocks.invalidate).toHaveBeenCalledOnce()
  })
  it('distinguishes a pending activation from a successful grant', async () => {
    mocks.status.mockResolvedValue({ data: { items: [{ ...sample, total_recharged: 10 }] } })
    const wrapper = render(); await flushPromises()
    expect(wrapper.text()).toContain('已达标，正在自动开通')
    expect(wrapper.find('[data-testid="reward-granted"]').exists()).toBe(false)
    expect(mocks.invalidate).not.toHaveBeenCalled()
  })
  it('hides absent activities and reports a load failure with a retry', async () => {
    mocks.status.mockResolvedValueOnce({ data: { items: [] } })
    const empty = render(); await flushPromises(); expect(empty.find('section').exists()).toBe(false)
    mocks.status.mockRejectedValueOnce({ message: '网络异常' })
    const failed = render(); await flushPromises(); expect(failed.get('[role="alert"]').text()).toContain('网络异常')
  })
})
