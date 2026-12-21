import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import PaymentView from '../PaymentView.vue'
import { PAYMENT_RECOVERY_STORAGE_KEY } from '@/components/payment/paymentFlow'
import { formatPaymentAmount } from '@/components/payment/currency'
import AmountInput from '@/components/payment/AmountInput.vue'
import SubscriptionPlanCard from '@/components/payment/SubscriptionPlanCard.vue'
import SubscriptionActionDialog from '@/components/subscription/SubscriptionActionDialog.vue'
import type { CheckoutInfoResponse, MethodLimit, SubscriptionPlan } from '@/types/payment'

const routeState = vi.hoisted(() => ({
  path: '/purchase',
  query: {} as Record<string, unknown>,
}))

const routerReplace = vi.hoisted(() => vi.fn())
const routerPush = vi.hoisted(() => vi.fn())
const routerResolve = vi.hoisted(() => vi.fn(() => ({ href: '/payment/stripe?mock=1' })))
const createOrder = vi.hoisted(() => vi.fn())
const paySubscriptionWithWallet = vi.hoisted(() => vi.fn())
const walletUser = vi.hoisted(() => ({ id: 17, username: 'demo-user', balance: 0, bonus_balance: 30 }))
const refreshUser = vi.hoisted(() => vi.fn())
const fetchActiveSubscriptions = vi.hoisted(() => vi.fn().mockResolvedValue(undefined))
const showError = vi.hoisted(() => vi.fn())
const showSuccess = vi.hoisted(() => vi.fn())
const showInfo = vi.hoisted(() => vi.fn())
const showWarning = vi.hoisted(() => vi.fn())
const getCheckoutInfo = vi.hoisted(() => vi.fn())
const getSubscriptionResetQuote = vi.hoisted(() => vi.fn())
const activeSubscriptions = vi.hoisted(() => [] as Array<{ id: number; group_id: number; expires_at: string }>)
const bridgeInvoke = vi.hoisted(() => vi.fn())

vi.mock('vue-router', async () => {
  const actual = await vi.importActual<typeof import('vue-router')>('vue-router')
  return {
    ...actual,
    useRoute: () => routeState,
    useRouter: () => ({
      replace: routerReplace,
      push: routerPush,
      resolve: routerResolve,
    }),
  }
})

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    user: walletUser,
    refreshUser,
  }),
}))

vi.mock('@/stores/payment', () => ({
  usePaymentStore: () => ({
    createOrder,
  }),
}))

vi.mock('@/stores/subscriptions', () => ({
  useSubscriptionStore: () => ({
    activeSubscriptions,
    fetchActiveSubscriptions,
  }),
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
    showInfo,
    showWarning,
  }),
}))

vi.mock('@/api/payment', () => ({
  paymentAPI: {
    getCheckoutInfo,
    getSubscriptionResetQuote,
    paySubscriptionWithWallet,
  },
}))

vi.mock('@/utils/device', () => ({
  isMobileDevice: () => true,
}))

function checkoutInfoFixture(overrides: Partial<CheckoutInfoResponse> = {}) {
  const wxpayMethod: MethodLimit = {
    daily_limit: 0,
    daily_used: 0,
    daily_remaining: 0,
    single_min: 0,
    single_max: 0,
    fee_rate: 0,
    available: true,
  }
  const data: CheckoutInfoResponse = {
    methods: {
      wxpay: wxpayMethod,
    },
    global_min: 0,
    global_max: 0,
    plans: [],
    balance_disabled: false,
    balance_recharge_multiplier: 1,
    subscription_usd_to_cny_rate: 0,
    recharge_fee_rate: 0,
    help_text: '',
    help_image_url: '',
    stripe_publishable_key: '',
  }

  return {
    data: { ...data, ...overrides },
  }
}

function checkoutInfoWithPlansFixture(options: {
  checkout?: Partial<CheckoutInfoResponse>
  method?: Partial<MethodLimit>
  plan?: Partial<SubscriptionPlan>
} = {}) {
  const base = checkoutInfoFixture(options.checkout).data
  const plan: SubscriptionPlan = {
    id: 7,
    group_id: 3,
    name: 'Starter',
    description: '',
    price: 128,
    original_price: 0,
    validity_days: 30,
    validity_unit: 'day',
    rate_multiplier: 1,
    daily_limit_usd: null,
    weekly_limit_usd: null,
    monthly_limit_usd: null,
    features: [],
    group_platform: 'openai',
    sort_order: 1,
    for_sale: true,
    group_name: 'OpenAI',
    ...options.plan,
  }

  return {
    data: {
      ...base,
      methods: {
        ...base.methods,
        wxpay: {
          ...base.methods.wxpay,
          ...options.method,
        },
      },
      plans: [plan],
    },
  }
}

function jsapiOrderFixture(resumeToken: string) {
  return {
    order_id: 123,
    amount: 88,
    pay_amount: 88,
    fee_rate: 0,
    expires_at: '2099-01-01T00:10:00.000Z',
    payment_type: 'wxpay',
    out_trade_no: 'sub2_jsapi_123',
    result_type: 'jsapi_ready' as const,
    resume_token: resumeToken,
    jsapi: {
      appId: 'wx123',
      timeStamp: '1712345678',
      nonceStr: 'nonce',
      package: 'prepay_id=wx123',
      signType: 'RSA',
      paySign: 'signed',
    },
  }
}

function oauthOrderFixture() {
  return {
    order_id: 456,
    amount: 128,
    pay_amount: 128,
    fee_rate: 0,
    expires_at: '2099-01-01T00:10:00.000Z',
    payment_type: 'wxpay',
    result_type: 'oauth_required' as const,
    oauth: {
      authorize_url: '/api/v1/auth/oauth/wechat/payment/start?payment_type=wxpay&redirect=%2Fpurchase%3Ffrom%3Dwechat',
      appid: 'wx123',
      scope: 'snsapi_base',
      redirect_url: '/auth/wechat/payment/callback',
    },
  }
}

async function mountSubscriptionConfirm(options: Parameters<typeof checkoutInfoWithPlansFixture>[0] = {}, reset?: 'success' | 'failure' | 'legacy') {
  vi.useRealTimers()
  routeState.path = '/purchase'
  routeState.query = {
    tab: 'subscription',
    group: '3',
  }
  if (reset) {
    routeState.query = { tab: 'subscription', reset_subscription: '5' }
    getSubscriptionResetQuote.mockReset()
    if (reset === 'failure') getSubscriptionResetQuote.mockRejectedValue(new Error('Reset unavailable'))
    else if (reset === 'legacy') getSubscriptionResetQuote.mockResolvedValueOnce({ data: { subscription_id: 5, plan_id: 0, group_id: 3, price: 0, validity_days: 30, plan_ids: [7, 8] } })
    else getSubscriptionResetQuote.mockResolvedValue({ data: { subscription_id: 5, plan_id: 7, group_id: 3, plan_name: 'Starter', price: 128, validity_days: 30 } })
  }
  routerReplace.mockReset().mockResolvedValue(undefined)
  routerPush.mockReset().mockResolvedValue(undefined)
  routerResolve.mockClear()
  createOrder.mockReset()
  refreshUser.mockReset()
  fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
  showError.mockReset()
  showInfo.mockReset()
  showWarning.mockReset()
  const checkout = checkoutInfoWithPlansFixture(options)
  if (reset === 'legacy') checkout.data.plans.push(
    { ...checkout.data.plans[0], id: 8, name: 'Alternative', price: 132 },
    { ...checkout.data.plans[0], id: 9, group_id: 99, name: 'Other group' },
  )
  getCheckoutInfo.mockReset().mockResolvedValue(checkout)
  bridgeInvoke.mockReset()
  window.localStorage.clear()
  ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

  const wrapper = shallowMount(PaymentView, {
    global: {
      stubs: {
        AppLayout: {
          template: '<div><slot /></div>',
        },
        Teleport: true,
        Transition: false,
      },
    },
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

async function mountRecharge() {
  vi.useRealTimers()
  routeState.path = '/purchase'
  routeState.query = {}
  routerReplace.mockReset().mockResolvedValue(undefined)
  routerPush.mockReset().mockResolvedValue(undefined)
  routerResolve.mockClear()
  createOrder.mockReset()
  refreshUser.mockReset()
  fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
  showError.mockReset()
  showInfo.mockReset()
  showWarning.mockReset()
  getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture({ global_max: 1000 }))
  bridgeInvoke.mockReset()
  window.localStorage.clear()
  ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

  const wrapper = shallowMount(PaymentView, {
    global: {
      stubs: {
        AppLayout: {
          template: '<div><slot /></div>',
        },
        Teleport: true,
        Transition: false,
      },
    },
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

async function mountSubscriptionPlanList(planCount: number, extraPlans: SubscriptionPlan[] = [], failLoad = false) {
  vi.useRealTimers()
  routeState.path = '/purchase'
  routeState.query = { tab: 'subscription' }
  routerReplace.mockReset().mockResolvedValue(undefined)
  routerPush.mockReset().mockResolvedValue(undefined)
  routerResolve.mockClear()
  createOrder.mockReset()
  refreshUser.mockReset()
  fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
  showError.mockReset()
  showInfo.mockReset()
  showWarning.mockReset()
  const basePlan = checkoutInfoWithPlansFixture().data.plans[0]
  const plans = Array.from({ length: planCount }, (_, index) => ({
    ...basePlan,
    id: index + 1,
    group_id: index + 3,
    name: `Plan ${index + 1}`,
    group_name: `OpenAI Group ${index + 1}`,
  }))
  getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture({ plans: [...plans, ...extraPlans] }))
  if (failLoad) getCheckoutInfo.mockRejectedValueOnce(new Error('Checkout unavailable'))
  bridgeInvoke.mockReset()
  window.localStorage.clear()
  ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

  const wrapper = shallowMount(PaymentView, {
    global: {
      stubs: {
        AppLayout: {
          template: '<div><slot /></div>',
        },
        Teleport: true,
        Transition: false,
      },
    },
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

beforeEach(() => { activeSubscriptions.splice(0) })

describe('PaymentView renewal action choice', () => {
  it.each(['extend', 'reset'] as const)('requires a choice from the renewal link and sends the %s order', async (action) => {
    activeSubscriptions.push({ id: 5, group_id: 3, expires_at: '2099-01-01T00:00:00Z' })
    getSubscriptionResetQuote.mockResolvedValue({ data: { subscription_id: 5, plan_id: 7, group_id: 3, plan_name: 'Starter', price: 128, validity_days: 30 } })
    const wrapper = await mountSubscriptionConfirm()
    const dialog = wrapper.getComponent(SubscriptionActionDialog)
    expect(dialog.props('show')).toBe(true)
    expect(createOrder).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="subscription-reset-confirmation"]').exists()).toBe(false)
    dialog.vm.$emit('confirm', action)
    await flushPromises()
    expect(dialog.props('show')).toBe(false)
    if (action === 'reset') {
      expect(getSubscriptionResetQuote).toHaveBeenCalledWith(5)
      expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: { tab: 'subscription', reset_subscription: '5' } })
      expect(wrapper.find('[data-testid="subscription-reset-confirmation"]').exists()).toBe(true)
    } else {
      expect(wrapper.find('[data-testid="subscription-extend-confirmation"]').exists()).toBe(true)
    }
    createOrder.mockRejectedValueOnce(new Error('Stop before payment'))
    await wrapper.findAll('button').find(button => button.text().includes(action === 'reset' ? 'userSubscriptions.resetPay' : 'payment.createOrder'))!.trigger('click')
    await flushPromises()
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({ order_type: 'subscription', plan_id: 7 }))
    expect(createOrder.mock.calls[0][0].subscription_reset_id).toBe(action === 'reset' ? 5 : undefined)
    wrapper.unmount()
  })

  it('prompts from a plan card and can cancel without creating an order', async () => {
    activeSubscriptions.push({ id: 5, group_id: 3, expires_at: '2099-01-01T00:00:00Z' })
    const wrapper = await mountSubscriptionPlanList(1)
    const card = wrapper.getComponent(SubscriptionPlanCard)
    card.vm.$emit('select', card.props('plan'))
    await flushPromises()
    const dialog = wrapper.getComponent(SubscriptionActionDialog)
    expect(fetchActiveSubscriptions).toHaveBeenCalledWith(true)
    expect(dialog.props('show')).toBe(true)
    dialog.vm.$emit('close')
    await flushPromises()
    expect(dialog.props('show')).toBe(false)
    expect(createOrder).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('keeps the choice open when reset is unavailable instead of extending', async () => {
    activeSubscriptions.push({ id: 5, group_id: 3, expires_at: '2099-01-01T00:00:00Z' })
    getSubscriptionResetQuote.mockRejectedValue(new Error('Original plan unavailable'))
    const wrapper = await mountSubscriptionConfirm()
    const dialog = wrapper.getComponent(SubscriptionActionDialog)
    dialog.vm.$emit('confirm', 'reset')
    await flushPromises()
    expect(dialog.props('show')).toBe(true)
    expect(dialog.props('error')).toContain('Original plan unavailable')
    expect(createOrder).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})

describe('PaymentView subscription plan grid', () => {
  it.each([3, 4, 6])('groups %i plans from separate groups by platform', async (planCount) => {
    const wrapper = await mountSubscriptionPlanList(planCount)
    const cards = wrapper.findAllComponents(SubscriptionPlanCard)
    const grids = wrapper.findAll('.grid.grid-cols-1')

    expect(cards).toHaveLength(planCount)
    expect(grids).toHaveLength(1)
    expect([...grids[0].element.classList]).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-1',
      'sm:grid-cols-2',
    ]))
    expect(wrapper.text()).toContain('payment.categories.gpt')
    expect(wrapper.text()).not.toContain('OpenAI Group')
    if (planCount === 3) expect(grids[0].element.classList).toContain('lg:grid-cols-3')
    if (planCount >= 4) expect(grids[0].element.classList).toContain('xl:grid-cols-4')
  })
})

describe('PaymentView model category tabs', () => {
  const plan = checkoutInfoWithPlansFixture().data.plans[0]

  it('switches and counts real plans without fetching or changing purchase data', async () => {
    const extraPlans = [
      { ...plan, id: 20, group_platform: 'anthropic', price: 25, monthly_limit_usd: 200 },
      { ...plan, id: 21, group_platform: 'deepseek', price: 7, rate_multiplier: 0.2 },
      { ...plan, id: 22, group_platform: 'gemini' },
      { ...plan, id: 23, group_platform: 'unknown', name: 'GPT name must not determine category' },
      { ...plan, id: 24, group_platform: undefined },
    ]
    const original = structuredClone(extraPlans)
    const wrapper = await mountSubscriptionPlanList(2, extraPlans)
    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs).toHaveLength(4)
    expect(tabs[0].attributes('aria-selected')).toBe('true')
    expect(tabs.map(tab => tab.text())).toEqual([
      'payment.categories.gpt2 payment.planCount', 'payment.categories.claude1 payment.planCount',
      'payment.categories.deepseek1 payment.planCount', 'payment.categories.other3 payment.planCount',
    ])
    const seen = new Set(wrapper.findAllComponents(SubscriptionPlanCard).map(card => card.props('plan').id))
    for (let index = 1; index < tabs.length; index++) {
      await tabs[index].trigger('click')
      const cards = wrapper.findAllComponents(SubscriptionPlanCard)
      cards.forEach(card => seen.add(card.props('plan').id))
      expect(tabs[index].attributes('aria-selected')).toBe('true')
    }
    expect(seen.size).toBe(7)
    expect(extraPlans).toEqual(original)
    await Promise.all([tabs[3].trigger('click'), tabs[0].trigger('click'), tabs[2].trigger('click')])
    expect(wrapper.findComponent(SubscriptionPlanCard).props('plan').id).toBe(21)
    await tabs[1].trigger('click')
    const card = wrapper.findComponent(SubscriptionPlanCard)
    expect(card.props('plan')).toEqual(extraPlans[0])
    card.vm.$emit('select', card.props('plan'))
    await flushPromises()
    createOrder.mockRejectedValueOnce(new Error('stop before provider'))
    await wrapper.findAll('button').find(button => button.text().includes('payment.createOrder'))!.trigger('click')
    await flushPromises()
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({ plan_id: 20, amount: 25, order_type: 'subscription' }))
    expect(getCheckoutInfo).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('defaults to the first nonempty category and hides empty categories', async () => {
    const wrapper = await mountSubscriptionPlanList(0, [{ ...plan, group_platform: 'deepseek' }])
    expect(wrapper.findAll('[role="tab"]')).toHaveLength(1)
    expect(wrapper.get('[role="tab"]').text()).toContain('payment.categories.deepseek')
    expect(wrapper.get('[role="tab"]').attributes('aria-selected')).toBe('true')
    wrapper.unmount()
  })

  it('handles empty plans and a failed checkout retry', async () => {
    const empty = await mountSubscriptionPlanList(0)
    expect(empty.text()).toContain('payment.noPlans')
    expect(empty.find('[role="tablist"]').exists()).toBe(false)
    empty.unmount()
    const wrapper = await mountSubscriptionPlanList(1, [], true)
    expect(wrapper.get('[role="alert"]').text()).toContain('Checkout unavailable')
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.findComponent(SubscriptionPlanCard).exists()).toBe(true)
    expect(getCheckoutInfo).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
})

describe('PaymentView recharge amounts', () => {
  it('keeps the existing presets and adds recharge amounts up to 1000', async () => {
    const wrapper = await mountRecharge()

    expect(wrapper.findComponent(AmountInput).props('amounts')).toEqual([
      10,
      20,
      50,
      100,
      200,
      300,
      500,
      800,
      1000,
    ])
  })
})

describe('PaymentView paid subscription reset', () => {
  it('requires a legacy plan choice, refreshes its quote and pays for the same subscription', async () => {
    const wrapper = await mountSubscriptionConfirm({}, 'legacy')
    expect(wrapper.get('[data-testid="subscription-reset-plan-selection"]').text()).toContain('userSubscriptions.resetSelectPlan')
    const cards = wrapper.findAllComponents(SubscriptionPlanCard)
    expect(cards.map(card => card.props('plan').id)).toEqual([7, 8])
    expect(wrapper.findAll('button').some(button => button.text().includes('userSubscriptions.resetPay'))).toBe(false)
    expect(createOrder).not.toHaveBeenCalled()
    getSubscriptionResetQuote.mockResolvedValueOnce({ data: { subscription_id: 5, plan_id: 8, group_id: 3, plan_name: 'Alternative', price: 135, validity_days: 30 } })
    cards[1].vm.$emit('select', cards[1].props('plan'))
    await flushPromises()
    expect(getSubscriptionResetQuote).toHaveBeenLastCalledWith(5, 8)
    expect(wrapper.get('[data-testid="subscription-reset-confirmation"]').exists()).toBe(true)
    createOrder.mockRejectedValueOnce(new Error('test stops before contacting a provider'))
    const pay = wrapper.findAll('button').find(button => button.text().includes('userSubscriptions.resetPay'))!
    await pay.trigger('click')
    await flushPromises()
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({ amount: 135, plan_id: 8, subscription_reset_id: 5 }))
    wrapper.unmount()
  })

  it('confirms the original term and sends the owned subscription ID with payment', async () => {
    const wrapper = await mountSubscriptionConfirm({ plan: { validity_days: 60 } }, 'success')
    expect(getSubscriptionResetQuote).toHaveBeenCalledWith(5)
    expect(wrapper.get('[data-testid="subscription-reset-confirmation"]').text()).toContain('userSubscriptions.resetDescription')
    const button = wrapper.findAll('button').find(button => button.text().includes('userSubscriptions.resetPay'))
    expect(button).toBeDefined()
    createOrder.mockRejectedValueOnce(new Error('test stops before contacting a provider'))
    await button!.trigger('click')
    await flushPromises()
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      amount: 128, order_type: 'subscription', plan_id: 7, subscription_reset_id: 5,
    }))
    wrapper.unmount()
  })

  it('does not fall back to an ordinary subscription purchase when the quote fails', async () => {
    const wrapper = await mountSubscriptionConfirm({}, 'failure')
    expect(wrapper.get('[role="alert"]').text()).toContain('Reset unavailable')
    expect(wrapper.findComponent(SubscriptionPlanCard).exists()).toBe(false)
    expect(createOrder).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})

describe('PaymentView subscription balance payments', () => {
  beforeEach(() => {
    walletUser.balance = 0
    paySubscriptionWithWallet.mockReset()
    showSuccess.mockClear()
    window.sessionStorage.clear()
  })

  it('uses main balance for the shortfall and sends the user to recharge', async () => {
    walletUser.balance = 2.25
    const wrapper = await mountSubscriptionConfirm({ plan: { balance_price: 5.25 } })
    await wrapper.get('button[aria-pressed="false"]').trigger('click')
    const wallet = wrapper.get('[data-testid="subscription-wallet-payment"]')
    expect(wallet.text()).toContain(formatPaymentAmount(5.25, 'USD'))
    expect(wallet.text()).toContain('payment.wallet.insufficient')
    expect(wrapper.findAll('button').find(button => button.text() === 'payment.methods.wallet ' + formatPaymentAmount(5.25, 'USD'))?.attributes('disabled')).toBeDefined()
    await wallet.get('button').trigger('click')
    expect(wrapper.findComponent(AmountInput).exists()).toBe(true)
    expect(paySubscriptionWithWallet).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('uses the same request key after an ambiguous failure', async () => {
    walletUser.balance = 10.5
    paySubscriptionWithWallet.mockRejectedValueOnce(new Error('Network error')).mockResolvedValueOnce({ data: { id: 1 } })
    const wrapper = await mountSubscriptionConfirm({ plan: { balance_price: 5.25 } })
    await wrapper.get('button[aria-pressed="false"]').trigger('click')
    const pay = wrapper.findAll('button').find(button => button.text() === 'payment.methods.wallet ' + formatPaymentAmount(5.25, 'USD'))
    expect(pay).toBeDefined()
    await pay!.trigger('click')
    await flushPromises()
    await pay!.trigger('click')
    await flushPromises()
    expect(paySubscriptionWithWallet).toHaveBeenCalledTimes(2)
    expect(paySubscriptionWithWallet.mock.calls[0]).toEqual([7, 5.25, expect.any(String), undefined])
    expect(paySubscriptionWithWallet.mock.calls[1]).toEqual(paySubscriptionWithWallet.mock.calls[0])
    expect(showSuccess).toHaveBeenCalledWith('payment.wallet.success')
    expect(refreshUser).toHaveBeenCalled()
    expect(createOrder).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('pays for the specific reset and returns to subscriptions', async () => {
    walletUser.balance = 80
    paySubscriptionWithWallet.mockResolvedValueOnce({ data: { id: 6 } })
    const wrapper = await mountSubscriptionConfirm({ plan: { balance_price: 79.9 } }, 'success')
    await wrapper.get('button[aria-pressed="false"]').trigger('click')
    const pay = wrapper.findAll('button').find(button => button.text() === 'userSubscriptions.resetPay ' + formatPaymentAmount(79.9, 'USD'))!
    await pay.trigger('click')
    await flushPromises()
    expect(paySubscriptionWithWallet).toHaveBeenCalledWith(7, 79.9, expect.any(String), 5)
    expect(createOrder).not.toHaveBeenCalled()
    expect(showSuccess).toHaveBeenCalledWith('userSubscriptions.resetSuccess')
    expect(routerPush).toHaveBeenCalledWith('/subscriptions')
    wrapper.unmount()
  })

  it('opens recharge when a paid reset exceeds main balance', async () => {
    const wrapper = await mountSubscriptionConfirm({ plan: { balance_price: 5.25 } }, 'success')
    await wrapper.get('button[aria-pressed="false"]').trigger('click')
    await wrapper.get('[data-testid="subscription-wallet-payment"] button').trigger('click')
    await flushPromises()
    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: { tab: 'recharge' } })
    expect(wrapper.findComponent(AmountInput).exists()).toBe(true)
    expect(paySubscriptionWithWallet).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})

describe('PaymentView subscription confirmation amounts', () => {
  it('shows converted CNY pay amount using the subscription rate, not the balance multiplier', async () => {
    const wrapper = await mountSubscriptionConfirm({
      checkout: {
        balance_recharge_multiplier: 0.14,
        subscription_usd_to_cny_rate: 7.15,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 9.99,
        original_price: 12.99,
      },
    })

    const text = wrapper.text()
    const convertedPrice = formatPaymentAmount(71.43, 'CNY')
    const convertedOriginalPrice = formatPaymentAmount(92.88, 'CNY')

    expect(text).toContain(convertedPrice)
    expect(text).toContain(convertedOriginalPrice)
    expect(text).not.toContain(formatPaymentAmount(9.99, 'CNY'))
    // 换算必须使用订阅汇率（×7.15），而不是余额倍率（÷0.14 = 71.36）
    expect(text).not.toContain(formatPaymentAmount(71.36, 'CNY'))
    expect(wrapper.findAll('button').some(button => button.text().includes(convertedPrice))).toBe(true)
  })

  it('keeps plan price when the subscription rate is not configured or payment currency is not CNY', async () => {
    // opt-in 回归锁：即使余额倍率已配置，未配置订阅汇率时 CNY 订阅仍按 price 直付
    const cnyWrapper = await mountSubscriptionConfirm({
      checkout: {
        balance_recharge_multiplier: 0.14,
        subscription_usd_to_cny_rate: 0,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 7.99,
      },
    })

    expect(cnyWrapper.text()).toContain(formatPaymentAmount(7.99, 'CNY'))
    expect(cnyWrapper.text()).not.toContain(formatPaymentAmount(57.07, 'CNY'))
    expect(cnyWrapper.text()).not.toContain(formatPaymentAmount(57.13, 'CNY'))

    const usdWrapper = await mountSubscriptionConfirm({
      checkout: {
        subscription_usd_to_cny_rate: 7.15,
      },
      method: {
        currency: 'USD',
      },
      plan: {
        price: 7.99,
        original_price: 9.99,
      },
    })

    expect(usdWrapper.text()).toContain(formatPaymentAmount(7.99, 'USD'))
    expect(usdWrapper.text()).toContain(formatPaymentAmount(9.99, 'USD'))
  })

  it('adds fee rate after CNY rate conversion to match backend pay_amount', async () => {
    const wrapper = await mountSubscriptionConfirm({
      checkout: {
        subscription_usd_to_cny_rate: 7.15,
        recharge_fee_rate: 2.5,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 9.99,
      },
    })

    const text = wrapper.text()
    const convertedPrice = formatPaymentAmount(71.43, 'CNY')
    const fee = formatPaymentAmount(1.79, 'CNY')
    const total = formatPaymentAmount(73.22, 'CNY')

    expect(text).toContain(convertedPrice)
    expect(text).toContain(fee)
    expect(text).toContain(total)
    expect(wrapper.findAll('button').some(button => button.text().includes(total))).toBe(true)
  })
})

describe('PaymentView payment recovery', () => {
  beforeEach(() => {
    vi.useRealTimers()
    routeState.path = '/purchase'
    routeState.query = {}
    routerReplace.mockReset().mockResolvedValue(undefined)
    routerPush.mockReset().mockResolvedValue(undefined)
    routerResolve.mockClear()
    createOrder.mockReset()
    refreshUser.mockReset()
    fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
    showError.mockReset()
    showInfo.mockReset()
    showWarning.mockReset()
    bridgeInvoke.mockReset()
    window.localStorage.clear()
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined
  })

  it('restores a custom EasyPay method as the selected payment method', async () => {
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({
      methods: {
        wxpay: checkoutInfoFixture().data.methods.wxpay,
        ldc: {
          daily_limit: 0,
          daily_used: 0,
          daily_remaining: 0,
          single_min: 0,
          single_max: 0,
          fee_rate: 0,
          available: true,
          display_name: 'LDC Pay',
        },
      },
    }))
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      orderId: 888,
      amount: 66,
      qrCode: 'ldc-qr',
      expiresAt: '2099-01-01T00:10:00.000Z',
      paymentType: 'ldc',
      payUrl: 'https://pay.example.com/ldc',
      outTradeNo: 'sub2_ldc_888',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 66,
      orderType: 'balance',
      paymentMode: 'popup',
      resumeToken: '',
      createdAt: Date.now(),
    }))

    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          AppLayout: {
            template: '<div><slot /></div>',
          },
          PaymentStatusPanel: {
            template: '<button data-test="payment-done" @click="$emit(\'done\')" />',
          },
          PaymentMethodSelector: {
            props: ['selected'],
            template: '<div data-test="method-selector">{{ selected }}</div>',
          },
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()
    await wrapper.find('[data-test="payment-done"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="method-selector"]').text()).toBe('ldc')
  })
})

describe('PaymentView WeChat JSAPI flow', () => {
  beforeEach(() => {
    routeState.path = '/purchase'
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-token-123',
    }
    routerReplace.mockReset().mockResolvedValue(undefined)
    routerPush.mockReset().mockResolvedValue(undefined)
    routerResolve.mockClear()
    createOrder.mockReset()
    refreshUser.mockReset()
    fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
    showError.mockReset()
    showInfo.mockReset()
    showWarning.mockReset()
    getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture())
    bridgeInvoke.mockReset()
    window.localStorage.clear()
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = {
      invoke: bridgeInvoke,
    }
  })

  it('resets payment state and redirects to /payment/result after JSAPI reports success', async () => {
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-123'))
    bridgeInvoke.mockImplementation((_action, _payload, callback) => {
      callback({ err_msg: 'get_brand_wcpay_request:ok' })
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: {} })
    expect(routerPush).toHaveBeenCalledWith({
      path: '/payment/result',
      query: {
        order_id: '123',
        out_trade_no: 'sub2_jsapi_123',
        resume_token: 'resume-token-123',
      },
    })
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('resets payment state when JSAPI reports cancellation', async () => {
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-cancel'))
    bridgeInvoke.mockImplementation((_action, _payload, callback) => {
      callback({ err_msg: 'get_brand_wcpay_request:cancel' })
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(showInfo).toHaveBeenCalledWith('payment.qr.cancelled')
    expect(routerPush).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('clears stale recovery state when JSAPI never becomes available', async () => {
    vi.useFakeTimers()
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-missing-bridge'))
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(4000)
    await flushPromises()
    await flushPromises()

    expect(showError).toHaveBeenCalledWith(
      'payment.errors.wechatJsapiUnavailable payment.errors.wechatOpenInWeChatHint',
    )
    expect(routerPush).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
    expect(wrapper.html()).not.toContain('payment-status-panel-stub')
  })

  it('clears a stale recovery snapshot before handling wechat resume callback params', async () => {
    createOrder.mockRejectedValueOnce(new Error('resume failed'))
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      orderId: 999,
      amount: 66,
      qrCode: 'stale-qr',
      expiresAt: '2099-01-01T00:10:00.000Z',
      paymentType: 'alipay',
      payUrl: 'https://pay.example.com/stale',
      outTradeNo: 'stale-out-trade-no',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 66,
      orderType: 'balance',
      paymentMode: 'popup',
      resumeToken: '',
      createdAt: Date.UTC(2099, 0, 1, 0, 0, 0),
    }))

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      wechat_resume_token: 'resume-token-123',
    }))
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('keeps subscription resume context for token-only WeChat callbacks', async () => {
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-subscription-7',
      payment_type: 'wxpay_direct',
      order_type: 'subscription',
      plan_id: '7',
    }
    getCheckoutInfo.mockResolvedValue(checkoutInfoWithPlansFixture())
    createOrder.mockResolvedValue(oauthOrderFixture())

    const originalLocation = window.location
    const locationState = {
      href: 'http://localhost/purchase',
      origin: 'http://localhost',
    }
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: locationState,
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: {} })
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      payment_type: 'wxpay',
      order_type: 'subscription',
      plan_id: 7,
      wechat_resume_token: 'resume-subscription-7',
    }))
    expect(locationState.href).toContain('/api/v1/auth/oauth/wechat/payment/start?')
    expect(new URL(locationState.href, 'http://localhost').searchParams.get('redirect')).toBe(
      '/purchase?from=wechat&payment_type=wxpay&order_type=subscription&plan_id=7',
    )

    Object.defineProperty(window, 'location', {
      configurable: true,
      value: originalLocation,
    })
  })

  it('falls back to QR flow when mobile WeChat payment is unavailable', async () => {
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-token-h5',
      payment_type: 'wxpay_direct',
    }
    createOrder
      .mockRejectedValueOnce({ reason: 'WECHAT_H5_NOT_AUTHORIZED' })
      .mockResolvedValueOnce({
        order_id: 778,
        amount: 88,
        pay_amount: 88,
        fee_rate: 0,
        expires_at: '2099-01-01T00:10:00.000Z',
        payment_type: 'wxpay',
        qr_code: 'weixin://wxpay/bizpayurl?pr=fallback-native',
        out_trade_no: 'sub2_qr_778',
      })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(createOrder).toHaveBeenNthCalledWith(1, expect.objectContaining({
      payment_type: 'wxpay',
      is_mobile: true,
      wechat_resume_token: 'resume-token-h5',
    }))
    expect(createOrder).toHaveBeenNthCalledWith(2, expect.objectContaining({
      payment_type: 'wxpay',
      is_mobile: false,
      payment_source: 'hosted_redirect',
    }))
    expect(showWarning).toHaveBeenCalledWith('payment.errors.mobilePaymentFallbackToQr')
    expect(showError).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toContain('weixin://wxpay/bizpayurl?pr=fallback-native')
  })
})
