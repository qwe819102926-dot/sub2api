import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import RechargeSubscriptionRewardAdmin from '../RechargeSubscriptionRewardAdmin.vue'
import messages from '@/i18n/locales/zh/rechargeSubscription'
import type { RechargeSubscriptionCampaign } from '@/api/rechargeSubscriptionRewards'

const mocks = vi.hoisted(() => ({ list: vi.fn(), save: vi.fn(), report: vi.fn(), showSuccess: vi.fn(), showError: vi.fn() }))
vi.mock('@/api/rechargeSubscriptionRewards', () => ({ rechargeSubscriptionRewardsAPI: mocks }))
vi.mock('@/stores/app', () => ({ useAppStore: () => mocks }))
const campaign: RechargeSubscriptionCampaign = { id: 3, title: '跨月充值活动', enabled: true, rules_locked: true, start_date: '2026-11-20', end_date: '2027-01-10', threshold: 10, currency: 'CNY', reward_group_id: 2, reward_days: 30 }
function render() { return mount(RechargeSubscriptionRewardAdmin, { props: { groups: [], plans: [] }, global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...messages, common: { refresh: '刷新', success: '成功', save: '保存', processing: '处理中', error: '错误' } } } })], stubs: { RouterLink: { template: '<a><slot /></a>' } } } }) }
describe('recharge activity configuration', () => {
  beforeEach(() => { vi.clearAllMocks(); mocks.list.mockResolvedValue({ data: { items: [campaign] } }); mocks.save.mockImplementation(async config => ({ data: { ...config, id: config.id || 4 } })); mocks.report.mockResolvedValue({ data: { campaign, total: 0, eligible_users: 0, granted_users: 0, items: [], page: 1 } }) })
  it('locks started rules but permits pausing without altering the activity dates', async () => {
    const wrapper = render(); await flushPromises()
    expect(wrapper.get<HTMLFieldSetElement>('fieldset').element.disabled).toBe(true)
    await wrapper.get('input[type="checkbox"]').setValue(false)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(mocks.save).toHaveBeenCalledOnce()
    expect(mocks.save.mock.calls[0][0]).toMatchObject({ id: 3, enabled: false, start_date: '2026-11-20', end_date: '2027-01-10' })
  })
  it('creates a separate activity with explicit dates and no monthly recurrence fields', async () => {
    const wrapper = render(); await flushPromises()
    await wrapper.findAll('button').find(button => button.text() === '新建活动')!.trigger('click')
    expect(wrapper.get<HTMLFieldSetElement>('fieldset').element.disabled).toBe(false)
    const dates = wrapper.findAll('input[type="date"]')
    await dates[0].setValue('2026-12-01'); await dates[1].setValue('2027-01-15')
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(mocks.save.mock.calls[0][0]).toMatchObject({ id: 0, start_date: '2026-12-01', end_date: '2027-01-15' })
    expect(mocks.save.mock.calls[0][0]).not.toHaveProperty('start_month')
    expect(mocks.save.mock.calls[0][0]).not.toHaveProperty('repeat')
  })
})
