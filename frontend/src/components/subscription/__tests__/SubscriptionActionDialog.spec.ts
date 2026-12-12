import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import SubscriptionActionDialog from '../SubscriptionActionDialog.vue'
import zh from '@/i18n/locales/zh'

describe('subscription action confirmation', () => {
  it('has no default selection, warns before reset, and blocks duplicate submission', async () => {
    const wrapper = mount(SubscriptionActionDialog, {
      props: { show: true, name: 'DeepSeek invitation', days: 30 },
      global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })], stubs: { BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' } } },
    })
    const confirm = wrapper.get('[data-testid="confirm-subscription-action"]')
    expect(confirm.attributes('disabled')).toBeDefined()
    expect(wrapper.find('input:checked').exists()).toBe(false)
    await wrapper.get('input[value="reset"]').setValue()
    expect(wrapper.text()).toContain('原订阅剩余时长不叠加')
    expect(wrapper.text()).toContain('30 天')
    await confirm.trigger('click')
    expect(wrapper.emitted('confirm')).toEqual([['reset']])
    await wrapper.setProps({ busy: true })
    expect(confirm.attributes('disabled')).toBeDefined()
    await wrapper.setProps({ busy: false, show: false })
    await wrapper.setProps({ show: true })
    expect(confirm.attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })
})
