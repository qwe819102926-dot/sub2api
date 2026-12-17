<template>
  <AppLayout>
    <div
      class="relative isolate mx-auto space-y-6"
      :class="activeTab === 'recharge' && paymentPhase === 'select' ? 'max-w-[94rem]' : 'max-w-7xl'"
    >
      <div v-if="loading" class="flex items-center justify-center py-20">
        <div class="h-8 w-8 animate-spin rounded-full border-4 border-primary-500 border-t-transparent"></div>
      </div>
      <div v-else-if="checkoutLoadError" class="card space-y-4 p-6 text-center" role="alert">
        <p class="text-sm text-red-600 dark:text-red-400">{{ checkoutLoadError }}</p>
        <button class="btn btn-secondary" @click="initializePaymentPage">{{ t('payment.categories.retry') }}</button>
      </div>
      <template v-else>
        <!-- Tab Switcher (hide during payment and subscription confirm) -->
        <div v-if="tabs.length > 1 && paymentPhase === 'select' && !selectedPlan && !resetRequested" class="flex flex-wrap justify-end gap-2">
          <button v-for="tab in tabs" :key="tab.key"
            type="button"
            class="flex min-h-11 flex-1 items-center justify-center gap-2 rounded-xl border px-4 text-sm font-semibold transition-colors sm:flex-none"
            :class="activeTab === tab.key
              ? 'border-sky-500 bg-white text-sky-700 dark:border-sky-500/70 dark:bg-sky-950 dark:text-sky-200'
              : 'border-gray-200 bg-white text-gray-600 hover:text-gray-900 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300 dark:hover:text-white'"
            :aria-pressed="activeTab === tab.key"
            @click="activeTab = tab.key"
          >
            <Icon :name="tab.key === 'recharge' ? 'creditCard' : 'calendar'" size="sm" aria-hidden="true" />
            {{ tab.label }}
          </button>
        </div>
        <!-- Payment in progress (shared by recharge and subscription) -->
        <template v-if="paymentPhase === 'paying'">
          <PaymentStatusPanel
            :order-id="paymentState.orderId"
            :amount="paymentState.amount"
            :pay-amount="paymentState.payAmount"
            :qr-code="paymentState.qrCode"
            :expires-at="paymentState.expiresAt"
            :payment-type="paymentState.paymentType"
            :pay-url="paymentState.payUrl"
            :order-type="paymentState.orderType"
            :currency="paymentState.currency || selectedCurrency"
            :out-trade-no="paymentState.outTradeNo"
            :mobile-alipay-deep-link="paymentState.alipayMobilePrecreateDeepLink"
            @done="onPaymentDone"
            @success="onPaymentSuccess"
            @settled="onPaymentSettled"
          />
        </template>
        <!-- Tab content (select phase) -->
        <template v-else>
          <!-- Top-up Tab -->
          <div v-if="activeTab === 'recharge'" class="recharge-layout">
            <div class="recharge-wallet min-w-0 space-y-3">
              <RechargeBalanceCard
                :brand="appStore.siteName"
                :balance="formatPaymentAmount(user?.balance ?? 0, 'USD', localeCode)"
              />
              <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-xl border border-gray-200 bg-white px-4 py-3 text-sm shadow-sm dark:border-dark-600 dark:bg-dark-800">
                <div class="flex min-w-0 flex-wrap items-center gap-2">
                  <Icon name="shield" size="sm" class="shrink-0 text-emerald-600 dark:text-emerald-400" aria-hidden="true" />
                  <span class="shrink-0 font-medium text-gray-900 dark:text-white">{{ t('payment.rechargeAccount') }}</span>
                  <span v-if="user?.username" class="min-w-0 break-all text-gray-600 dark:text-gray-300">{{ user.username }}</span>
                </div>
                <div v-if="enabledMethods.length" class="flex items-center gap-1.5 text-gray-600 dark:text-gray-300">
                  <Icon name="bolt" size="sm" class="text-emerald-600 dark:text-emerald-400" aria-hidden="true" />
                  <span>{{ t('payment.fee') }} <span class="font-semibold tabular-nums text-gray-900 dark:text-white">{{ feeRate }}%</span></span>
                </div>
              </div>
              <div v-if="checkout.recharge_bonus" class="flex items-start gap-3 rounded-xl border border-gray-200 bg-white px-4 py-3 shadow-sm dark:border-dark-600 dark:bg-dark-800">
                <Icon name="gift" size="md" class="mt-0.5 shrink-0 text-amber-700 dark:text-amber-300" aria-hidden="true" />
                <div class="min-w-0">
                  <h3 class="text-sm font-semibold text-amber-800 dark:text-amber-300">{{ t('payment.activities.rechargeTitle') }}</h3>
                  <p class="mt-1 text-xs leading-relaxed text-gray-600 dark:text-gray-300">
                    {{ t(checkout.recharge_bonus.enabled ? 'payment.activities.rechargeHint' : 'common.disabled') }}
                  </p>
                </div>
              </div>
            </div>
            <div v-if="enabledMethods.length === 0" class="card py-16 text-center">
              <p class="text-gray-500 dark:text-gray-400">{{ t('payment.notAvailable') }}</p>
            </div>
            <div v-else class="recharge-panel min-w-0 space-y-4 rounded-[1.25rem] border border-gray-200/90 bg-white p-4 shadow-sm dark:border-dark-600 dark:bg-dark-800 sm:p-6">
              <div>
                <AmountInput
                  v-model="amount"
                  :amounts="[10, 20, 50, 100, 200, 300, 500, 800, 1000]"
                  :min="globalMinAmount"
                  :max="globalMaxAmount"
                  :reward-tiers="checkout.recharge_bonus?.enabled ? checkout.recharge_bonus.tiers : []"
                  :lottery-threshold="checkout.recharge_lottery?.enabled ? checkout.recharge_lottery.threshold : 0"
                  :multiplier="balanceRechargeMultiplier"
                />
                <p v-if="amountError" class="mt-2 text-xs text-amber-700 dark:text-amber-300">{{ amountError }}</p>
              </div>
              <PaymentMethodSelector
                class="recharge-methods border-t border-gray-200 pt-4 dark:border-dark-600"
                :methods="methodOptions"
                :selected="selectedMethod"
                @select="selectedMethod = $event"
              />
              <dl class="space-y-2 rounded-xl border border-gray-200 bg-gray-50 p-3.5 text-sm dark:border-dark-600 dark:bg-dark-900/60">
                <div class="grid grid-cols-2 gap-x-3">
                  <div class="min-w-0">
                    <dt class="text-xs text-gray-600 dark:text-gray-400">{{ t('payment.paymentAmount') }}</dt>
                    <dd class="mt-1 break-words font-semibold tabular-nums text-gray-900 dark:text-white">{{ formatSelectedPaymentAmount(validAmount) }}</dd>
                  </div>
                  <div class="min-w-0 border-l border-gray-200 pl-3 dark:border-dark-600">
                    <dt class="text-xs font-semibold text-gray-700 dark:text-gray-300">{{ t('payment.actualPay') }}</dt>
                    <dd class="mt-1 break-words text-xl font-bold leading-none tabular-nums text-gray-900 dark:text-white">{{ formatSelectedPaymentAmount(totalAmount) }}</dd>
                  </div>
                </div>
                <div v-if="validAmount > 0 && feeRate > 0" class="flex flex-wrap justify-between gap-x-3 border-t border-gray-200 pt-2 dark:border-dark-600">
                  <dt class="text-gray-600 dark:text-gray-400">{{ t('payment.fee') }} ({{ feeRate }}%)</dt>
                  <dd class="text-gray-900 dark:text-white">{{ formatSelectedPaymentAmount(feeAmount) }}</dd>
                </div>
                <div v-if="validAmount > 0 && balanceRechargeMultiplier !== 1" class="flex flex-wrap justify-between gap-x-3" :class="{ 'border-t border-gray-200 pt-2 dark:border-dark-600': feeRate <= 0 }">
                  <dt class="text-gray-600 dark:text-gray-400">{{ t('payment.creditedBalance') }}</dt>
                  <dd class="text-gray-900 dark:text-white">${{ creditedAmount.toFixed(2) }}</dd>
                </div>
                <div v-if="validAmount > 0 && rechargeBonus > 0" class="flex flex-wrap justify-between gap-x-3 border-t border-gray-200 pt-2 dark:border-dark-600">
                  <dt class="text-gray-600 dark:text-gray-400">{{ t('payment.activities.rechargeBonus') }}</dt>
                  <dd class="font-medium text-amber-700 dark:text-amber-300">+${{ rechargeBonus.toFixed(2) }}</dd>
                </div>
                <div v-if="validAmount > 0 && rechargeBonus > 0" class="flex flex-wrap justify-between gap-x-3">
                  <dt class="font-medium text-gray-700 dark:text-gray-300">{{ t('payment.activities.totalCredited') }}</dt>
                  <dd class="font-semibold text-emerald-700 dark:text-emerald-400">${{ (creditedAmount + rechargeBonus).toFixed(2) }}</dd>
                </div>
              </dl>
              <p v-if="validAmount > 0 && balanceRechargeMultiplier !== 1" class="text-xs text-gray-600 dark:text-gray-400">
                {{ t('payment.rechargeRatePreview', { currency: selectedCurrency, usd: balanceRechargeMultiplier.toFixed(2) }) }}
              </p>
              <button type="button" :class="['btn recharge-submit w-full py-3 text-base font-medium', paymentButtonClass]" :disabled="!canSubmit || submitting" @click="handleSubmitRecharge">
                <span v-if="submitting" class="flex items-center justify-center gap-2">
                  <span class="h-4 w-4 animate-spin rounded-full border-2 border-white border-t-transparent"></span>
                  {{ t('common.processing') }}
                </span>
                <span v-else>{{ t('payment.createOrder') }} {{ formatSelectedPaymentAmount(totalAmount) }}</span>
              </button>
            </div>
          </div>
          <!-- Subscribe Tab -->
          <template v-else-if="activeTab === 'subscription'">
            <!-- Subscription confirm (inline, replaces plan list) -->
            <template v-if="selectedPlan">
              <div v-if="resetQuote" class="rounded-xl border border-amber-200 bg-amber-50 p-4 dark:border-amber-800 dark:bg-amber-950/30" role="note" data-testid="subscription-reset-confirmation">
                <h3 class="font-semibold text-amber-900 dark:text-amber-200">{{ t('userSubscriptions.resetTitle') }}</h3>
                <p class="mt-2 text-sm leading-relaxed text-amber-800 dark:text-amber-300">{{ t('userSubscriptions.resetDescription', { days: resetQuote.validity_days }) }}</p>
              </div>
              <div v-else-if="activeSubscriptions.some(sub => sub.group_id === selectedPlan?.group_id)" class="rounded-xl bg-primary-50 p-4 text-sm dark:bg-primary-900/20" role="note" data-testid="subscription-extend-confirmation">
                <h3 class="font-semibold">{{ t('subscriptionAction.extend') }}</h3>
                <p class="mt-2">{{ t('subscriptionAction.extendDescription') }}</p>
              </div>
              <div class="card p-5">
                <!-- Header: platform badge + plan name -->
                <div class="mb-3 flex flex-wrap items-center gap-2">
                  <span :class="['rounded-md border px-2 py-0.5 text-xs font-medium', planBadgeClass]">
                    {{ platformLabel(selectedPlan.group_platform || '') }}
                  </span>
                  <h3 class="text-lg font-bold text-gray-900 dark:text-white">{{ selectedPlan.name }}</h3>
                </div>
                <!-- Price -->
                <div class="flex items-baseline gap-2">
                  <span v-if="selectedPlan.original_price" class="text-sm text-gray-400 line-through dark:text-gray-500">
                    {{ formatSelectedSubscriptionPaymentAmount(selectedPlan.original_price) }}
                  </span>
                  <span :class="['text-3xl font-bold', planTextClass]">{{ formatSelectedSubscriptionPaymentAmount(selectedPlan.price) }}</span>
                  <span class="text-sm text-gray-500 dark:text-gray-400">/ {{ planValiditySuffix }}</span>
                </div>
                <!-- Description -->
                <p v-if="selectedPlan.description" class="mt-2 text-sm leading-relaxed text-gray-500 dark:text-gray-400">
                  {{ selectedPlan.description }}
                </p>
                <!-- Rate + Limits grid -->
                <div class="mt-3 grid grid-cols-2 gap-3">
                  <div>
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.rate') }}</span>
                    <div class="flex items-baseline">
                      <span :class="['text-lg font-bold', planTextClass]">×{{ selectedPlan.rate_multiplier ?? 1 }}</span>
                    </div>
                  </div>
                  <div v-if="planHasPeakRate(selectedPlan)">
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.peakRate') }}</span>
                    <div class="text-sm font-semibold text-amber-700 dark:text-amber-300">
                      {{ planPeakRateLabel(selectedPlan) }}
                    </div>
                  </div>
                  <div v-if="selectedPlan.daily_limit_usd != null">
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.dailyLimit') }}</span>
                    <div class="text-lg font-semibold text-gray-800 dark:text-gray-200">${{ selectedPlan.daily_limit_usd }}</div>
                  </div>
                  <div v-if="selectedPlan.weekly_limit_usd != null">
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.weeklyLimit') }}</span>
                    <div class="text-lg font-semibold text-gray-800 dark:text-gray-200">${{ selectedPlan.weekly_limit_usd }}</div>
                  </div>
                  <div v-if="selectedPlan.monthly_limit_usd != null">
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.monthlyLimit') }}</span>
                    <div class="text-lg font-semibold text-gray-800 dark:text-gray-200">${{ selectedPlan.monthly_limit_usd }}</div>
                  </div>
                  <div v-if="selectedPlan.daily_limit_usd == null && selectedPlan.weekly_limit_usd == null && selectedPlan.monthly_limit_usd == null">
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.quota') }}</span>
                    <div class="text-lg font-semibold text-gray-800 dark:text-gray-200">{{ t('payment.planCard.unlimited') }}</div>
                  </div>
                </div>
              </div>
              <div v-if="enabledMethods.length >= 1" class="card p-6">
                <PaymentMethodSelector
                  :methods="subMethodOptions"
                  :selected="selectedMethod"
                  @select="selectedMethod = $event"
                />
              </div>
              <div v-if="feeRate > 0 && selectedPlan.price > 0" class="card p-6">
                <div class="space-y-2 text-sm">
                  <div class="flex justify-between">
                    <span class="text-gray-500 dark:text-gray-400">{{ t('payment.amountLabel') }}</span>
                    <span class="text-gray-900 dark:text-white">{{ formatSelectedPaymentAmount(subPaymentAmount) }}</span>
                  </div>
                  <div class="flex justify-between">
                    <span class="text-gray-500 dark:text-gray-400">{{ t('payment.fee') }} ({{ feeRate }}%)</span>
                    <span class="text-gray-900 dark:text-white">{{ formatSelectedPaymentAmount(subFeeAmount) }}</span>
                  </div>
                  <div class="flex justify-between border-t border-gray-200 pt-2 dark:border-dark-600">
                    <span class="font-medium text-gray-700 dark:text-gray-300">{{ t('payment.actualPay') }}</span>
                    <span class="text-lg font-bold text-primary-600 dark:text-primary-400">{{ formatSelectedPaymentAmount(subTotalAmount) }}</span>
                  </div>
                </div>
              </div>
              <button :class="['btn w-full py-3 text-base font-medium', paymentButtonClass]" :disabled="!canSubmitSubscription || submitting" @click="confirmSubscribe">
                <span v-if="submitting" class="flex items-center justify-center gap-2">
                  <span class="h-4 w-4 animate-spin rounded-full border-2 border-white border-t-transparent"></span>
                  {{ t('common.processing') }}
                </span>
                <span v-else>{{ t(resetQuote ? 'userSubscriptions.resetPay' : 'payment.createOrder') }} {{ formatSelectedPaymentAmount(subTotalAmount) }}</span>
              </button>
              <button class="btn btn-secondary w-full" @click="resetRequested ? router.push('/subscriptions') : selectedPlan = null">{{ t('common.cancel') }}</button>
            </template>
            <!-- Plan list -->
            <div v-else-if="resetPlanChoices.length" class="card space-y-4 p-6" data-testid="subscription-reset-plan-selection">
              <h3 class="text-lg font-semibold">{{ t('userSubscriptions.resetSelectPlan') }}</h3>
              <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('userSubscriptions.resetSelectPlanDescription', { days: resetQuote?.validity_days }) }}</p>
              <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
                <SubscriptionPlanCard v-for="plan in resetPlanChoices" :key="plan.id" :plan="plan" :action-label="t('userSubscriptions.resetChoosePlan')" @select="chooseResetPlan" />
              </div>
              <p v-if="errorMessage" class="text-sm text-red-600" role="alert">{{ errorMessage }}</p>
              <button class="btn btn-secondary" @click="router.push('/subscriptions')">{{ t('common.cancel') }}</button>
            </div>
            <div v-else-if="resetRequested" class="card p-6" role="alert">
              <p class="text-sm text-red-600 dark:text-red-400">{{ errorMessage || t('userSubscriptions.resetUnavailable') }}</p>
              <button class="btn btn-secondary mt-4" @click="router.push('/subscriptions')">{{ t('common.cancel') }}</button>
            </div>
            <template v-else>
              <div v-if="checkout.plans.length === 0" class="card py-16 text-center">
                <Icon name="gift" size="xl" class="mx-auto mb-3 text-gray-300 dark:text-dark-600" />
                <p class="text-gray-500 dark:text-gray-400">{{ t('payment.noPlans') }}</p>
              </div>
              <div v-else class="min-w-0 space-y-5">
                <div role="tablist" :aria-label="t('payment.categories.label')" class="flex gap-3 overflow-x-auto pb-1 md:gap-4">
                  <button v-for="category in subscriptionGroups" :id="`subscription-tab-${category.key}`" :key="category.key"
                    type="button" role="tab" :aria-selected="activeCategory === category.key" :aria-controls="activeCategory === category.key ? `subscription-panel-${category.key}` : undefined"
                    :tabindex="activeCategory === category.key ? 0 : -1"
                    class="relative flex min-w-[170px] shrink-0 items-center gap-3 rounded-t-xl border-b-2 px-4 py-3 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-green-500 md:min-w-0 md:flex-1"
                    :class="activeCategory === category.key ? 'border-green-500 bg-green-50 text-green-700 dark:bg-green-500/10 dark:text-green-400' : 'border-transparent bg-gray-100/80 text-gray-600 hover:bg-gray-100 dark:bg-dark-800 dark:text-gray-400 dark:hover:bg-dark-700'"
                    @click="selectedCategory = category.key" @keydown="handleCategoryKeydown($event, category.key)">
                    <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-white/70 dark:bg-dark-900/60">
                      <PlatformIcon :platform="category.platform || undefined" size="lg" aria-hidden="true" />
                    </span>
                    <span class="min-w-0">
                      <span class="block whitespace-nowrap text-sm font-semibold">{{ t(`payment.categories.${category.key}`) }}</span>
                      <span class="mt-0.5 block whitespace-nowrap text-xs opacity-75">{{ category.plans.length }} {{ t('payment.planCount') }}</span>
                    </span>
                  </button>
                </div>
                <section v-if="activeCategoryGroup" :id="`subscription-panel-${activeCategory}`" role="tabpanel" :aria-labelledby="`subscription-tab-${activeCategory}`" class="rounded-2xl border border-gray-200/80 bg-white/90 p-4 shadow-sm dark:border-dark-700 dark:bg-dark-900/80 md:p-5">
                  <header class="mb-5 flex items-center justify-between gap-4">
                    <div class="flex min-w-0 items-center gap-3">
                      <div class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-green-50 text-green-600 dark:bg-green-500/10 dark:text-green-400">
                        <PlatformIcon :platform="activeCategoryGroup.platform || undefined" size="lg" />
                      </div>
                      <div class="min-w-0">
                        <h2 class="truncate text-xl font-bold text-gray-900 dark:text-white">{{ t(`payment.categories.${activeCategory}`) }}</h2>
                        <p class="text-sm text-gray-500 dark:text-gray-400">{{ activeCategoryGroup.platform ? platformLabel(activeCategoryGroup.platform) : t('payment.categories.moreModels') }}</p>
                      </div>
                    </div>
                    <span class="shrink-0 text-sm text-gray-400 dark:text-gray-500">{{ activeCategoryGroup.plans.length }} {{ t('payment.planCount') }}</span>
                  </header>
                  <div :class="planGridClass(activeCategoryGroup.plans.length)">
                    <SubscriptionPlanCard v-for="plan in activeCategoryGroup.plans" :key="plan.id" :plan="plan" :active-subscriptions="activeSubscriptions" @select="selectPlan" />
                  </div>
                </section>
              </div>
              <!-- Active subscriptions (compact, below plan list) -->
              <div v-if="activeSubscriptions.length > 0">
                <p class="mb-2 text-xs font-medium text-gray-400 dark:text-gray-500">{{ t('payment.activeSubscription') }}</p>
                <div class="space-y-2">
                  <div v-for="sub in activeSubscriptions" :key="sub.id"
                    class="flex items-center gap-3 rounded-xl border border-gray-100 bg-white px-3 py-2 dark:border-dark-700 dark:bg-dark-800">
                    <div :class="['h-6 w-1 shrink-0 rounded-full', platformAccentBarClass(sub.group?.platform || '')]" />
                    <div class="min-w-0 flex-1">
                      <div class="flex items-center gap-1.5">
                        <span class="truncate text-xs font-semibold text-gray-900 dark:text-white">{{ sub.group?.name || t('payment.groupFallback', { id: sub.group_id }) }}</span>
                        <span :class="['shrink-0 rounded-full px-1.5 py-0.5 text-[9px] font-medium', platformBadgeLightClass(sub.group?.platform || '')]">{{ platformLabel(sub.group?.platform || '') }}</span>
                      </div>
                      <div class="flex flex-wrap gap-x-3 text-[11px] text-gray-400 dark:text-gray-500">
                        <span>{{ t('payment.planCard.rate') }}: ×{{ sub.group?.rate_multiplier ?? 1 }}</span>
                        <span v-if="subscriptionHasPeakRate(sub)">{{ t('payment.planCard.peakRate') }}: {{ subscriptionPeakRateLabel(sub) }}</span>
                        <span v-if="sub.group?.daily_limit_usd == null && sub.group?.weekly_limit_usd == null && sub.group?.monthly_limit_usd == null">{{ t('payment.planCard.quota') }}: {{ t('payment.planCard.unlimited') }}</span>
                        <span v-if="sub.expires_at">{{ t('userSubscriptions.daysRemaining', { days: getDaysRemaining(sub.expires_at) }) }}</span>
                        <span v-else>{{ t('userSubscriptions.noExpiration') }}</span>
                      </div>
                    </div>
                    <span class="badge badge-success shrink-0 text-[10px]">{{ t('userSubscriptions.status.active') }}</span>
                  </div>
                </div>
              </div>
            </template>
          </template>
        </template>
        <div v-if="(checkout.help_text || checkout.help_image_url) && paymentPhase === 'select' && !selectedPlan" class="card p-4">
          <div class="flex flex-col items-center gap-3">
            <img v-if="checkout.help_image_url" :src="checkout.help_image_url" alt=""
              class="h-40 max-w-full cursor-pointer rounded-lg object-contain transition-opacity hover:opacity-80"
              @click="previewImage = checkout.help_image_url" />
            <p v-if="checkout.help_text" class="text-center text-sm text-gray-500 dark:text-gray-400">{{ checkout.help_text }}</p>
          </div>
        </div>
        <div v-if="activeTab === 'recharge' && paymentPhase === 'select'" class="recharge-backdrop !mt-0" aria-hidden="true">
          <span class="recharge-currency recharge-currency--note">$</span>
          <span class="recharge-currency recharge-currency--coin">¥</span>
          <span class="recharge-currency recharge-currency--note">€</span>
          <span class="recharge-currency recharge-currency--coin">$</span>
          <span class="recharge-currency recharge-currency--note">¥</span>
          <span class="recharge-currency recharge-currency--coin">€</span>
        </div>
      </template>
    </div>
    <SubscriptionActionDialog
      :show="!!pendingRenewalPlan"
      :name="pendingRenewalSubscription?.group?.name || pendingRenewalPlan?.group_name || pendingRenewalPlan?.name || ''"
      :expires-at="pendingRenewalSubscription?.expires_at"
      :busy="submitting"
      :error="renewalChoiceError"
      paid
      @close="pendingRenewalPlan = null"
      @confirm="confirmRenewalAction"
    />
    <!-- Renewal Plan Selection Modal -->
    <Teleport to="body">
      <Transition name="modal">
        <div v-if="showRenewalModal" class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm p-4" @click.self="closeRenewalModal">
          <div class="relative w-full max-w-lg rounded-2xl border border-gray-200 bg-white p-6 shadow-2xl dark:border-dark-700 dark:bg-dark-900">
            <!-- Close button -->
            <button class="absolute right-4 top-4 rounded-lg p-1 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-200" @click="closeRenewalModal">
              <svg class="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" /></svg>
            </button>
            <h3 class="mb-4 text-lg font-semibold text-gray-900 dark:text-white">{{ t('payment.selectPlan') }}</h3>
            <div class="space-y-4">
              <SubscriptionPlanCard v-for="plan in renewalPlans" :key="plan.id" :plan="plan" :active-subscriptions="activeSubscriptions" @select="selectPlanFromModal" />
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
    <!-- Image Preview Overlay -->
    <Teleport to="body">
      <Transition name="modal">
        <div v-if="previewImage" class="fixed inset-0 z-[60] flex items-center justify-center bg-black/70 backdrop-blur-sm" @click="previewImage = ''">
          <img :src="previewImage" alt="" class="max-h-[85vh] max-w-[90vw] rounded-xl object-contain shadow-2xl" />
        </div>
      </Transition>
    </Teleport>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { usePaymentStore } from '@/stores/payment'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { useAppStore } from '@/stores'
import { paymentAPI } from '@/api/payment'
import type { SubscriptionResetQuote } from '@/api/payment'
import { extractApiErrorMessage, extractI18nErrorMessage } from '@/utils/apiError'
import { isMobileDevice } from '@/utils/device'
import { hasPeakRate, formatPeakRateWindow, serverTimezoneLabel, type PeakRateFields } from '@/utils/peak-rate'
import type { SubscriptionPlan, CheckoutInfoResponse, CreateOrderResult, OrderType } from '@/types/payment'
import AppLayout from '@/components/layout/AppLayout.vue'
import AmountInput from '@/components/payment/AmountInput.vue'
import RechargeBalanceCard from '@/components/payment/RechargeBalanceCard.vue'
import PaymentMethodSelector from '@/components/payment/PaymentMethodSelector.vue'
import { METHOD_ORDER, getPaymentPopupFeatures, isBuiltInAlipayMethod, isBuiltInWxpayMethod } from '@/components/payment/providerConfig'
import {
  PAYMENT_RECOVERY_STORAGE_KEY,
  buildCreateOrderPayload,
  clearPaymentRecoverySnapshot,
  decidePaymentLaunch,
  getVisibleMethods,
  normalizeVisibleMethod,
  readPaymentRecoverySnapshot,
  type PaymentRecoverySnapshot,
  writePaymentRecoverySnapshot,
} from '@/components/payment/paymentFlow'
import { platformAccentBarClass, platformBadgeLightClass, platformBadgeClass, platformTextClass, platformLabel } from '@/utils/platformColors'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import SubscriptionPlanCard from '@/components/payment/SubscriptionPlanCard.vue'
import SubscriptionActionDialog from '@/components/subscription/SubscriptionActionDialog.vue'
import { groupSubscriptionPlans, type SubscriptionCategoryKey } from '@/components/payment/subscriptionCategories'
import PaymentStatusPanel from '@/components/payment/PaymentStatusPanel.vue'
import Icon from '@/components/icons/Icon.vue'
import { DEFAULT_PAYMENT_CURRENCY, formatPaymentAmount, normalizePaymentCurrency } from '@/components/payment/currency'
import { planValiditySuffix as validitySuffixOf } from '@/components/payment/validity'
import type { PaymentMethodOption } from '@/components/payment/PaymentMethodSelector.vue'
import { buildPaymentErrorToastMessage, describePaymentScenarioError } from './paymentUx'
import { hasWechatResumeQuery, parseWechatResumeRoute, stripWechatResumeQuery } from './paymentWechatResume'

const i18n = useI18n()
const { t } = i18n
const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const paymentStore = usePaymentStore()
const subscriptionStore = useSubscriptionStore()
const appStore = useAppStore()

const user = computed(() => authStore.user)
const activeSubscriptions = computed(() => subscriptionStore.activeSubscriptions)

function getDaysRemaining(expiresAt: string): number {
  const diff = new Date(expiresAt).getTime() - Date.now()
  return Math.max(0, Math.ceil(diff / (1000 * 60 * 60 * 24)))
}

function subscriptionHasPeakRate(sub: { group?: PeakRateFields | null }): boolean {
  return hasPeakRate(sub.group)
}

function subscriptionPeakRateLabel(sub: { group?: PeakRateFields | null }): string {
  return formatPeakRateWindow(sub.group, serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset))
}

const loading = ref(true)
const submitting = ref(false)
const errorMessage = ref('')
const errorHintMessage = ref('')
const activeTab = ref<'recharge' | 'subscription'>('recharge')
const amount = ref<number | null>(null)
const selectedMethod = ref('')
const selectedPlan = ref<SubscriptionPlan | null>(null)
const resetRequested = computed(() => route.query.reset_subscription !== undefined)
const resetQuote = ref<SubscriptionResetQuote | null>(null)
const resetPlanChoices = computed(() => checkout.value.plans.filter(plan => resetQuote.value?.plan_ids?.includes(plan.id) && plan.group_id === resetQuote.value.group_id))
const previewImage = ref('')

const paymentPhase = ref<'select' | 'paying'>('select')

interface CreateOrderOptions {
  openid?: string
  wechatResumeToken?: string
  paymentType?: string
  isResume?: boolean
  mobileQrFallbackAttempted?: boolean
}

interface WeixinJSBridgeLike {
  invoke(
    action: string,
    payload: Record<string, unknown>,
    callback: (result: Record<string, unknown>) => void,
  ): void
}

function emptyPaymentState(): PaymentRecoverySnapshot {
  return {
    orderId: 0,
    amount: 0,
    qrCode: '',
    expiresAt: '',
    paymentType: '',
    payUrl: '',
    outTradeNo: '',
    clientSecret: '',
    intentId: '',
    currency: '',
    countryCode: '',
    paymentEnv: '',
    payAmount: 0,
    orderType: '',
    paymentMode: '',
    resumeToken: '',
    alipayMobilePrecreateDeepLink: false,
    createdAt: 0,
  }
}

function getWeixinJSBridge(): WeixinJSBridgeLike | undefined {
  return (window as Window & { WeixinJSBridge?: WeixinJSBridgeLike }).WeixinJSBridge
}

function waitForWeixinJSBridge(timeoutMs = 4000): Promise<WeixinJSBridgeLike | null> {
  const existing = getWeixinJSBridge()
  if (existing) return Promise.resolve(existing)

  return new Promise((resolve) => {
    let settled = false
    const finish = (bridge: WeixinJSBridgeLike | null) => {
      if (settled) return
      settled = true
      document.removeEventListener('WeixinJSBridgeReady', handleReady)
      document.removeEventListener('onWeixinJSBridgeReady', handleReady)
      window.clearTimeout(timer)
      resolve(bridge)
    }
    const handleReady = () => finish(getWeixinJSBridge() ?? null)
    const timer = window.setTimeout(() => finish(getWeixinJSBridge() ?? null), timeoutMs)
    document.addEventListener('WeixinJSBridgeReady', handleReady, false)
    document.addEventListener('onWeixinJSBridgeReady', handleReady, false)
  })
}

async function invokeWechatJsapiPayment(payload: Record<string, unknown>): Promise<Record<string, unknown>> {
  const bridge = await waitForWeixinJSBridge()
  if (!bridge) {
    throw new Error('WECHAT_JSAPI_UNAVAILABLE')
  }
  return new Promise((resolve) => {
    bridge.invoke('getBrandWCPayRequest', payload, (result) => resolve(result || {}))
  })
}

const paymentState = ref<PaymentRecoverySnapshot>(emptyPaymentState())

function persistRecoverySnapshot(snapshot: PaymentRecoverySnapshot) {
  if (typeof window === 'undefined' || !snapshot.orderId) return
  writePaymentRecoverySnapshot(window.localStorage, snapshot, PAYMENT_RECOVERY_STORAGE_KEY)
}

function removeRecoverySnapshot() {
  if (typeof window === 'undefined') return
  clearPaymentRecoverySnapshot(window.localStorage, PAYMENT_RECOVERY_STORAGE_KEY)
}

function resetPayment() {
  paymentPhase.value = 'select'
  paymentState.value = emptyPaymentState()
  removeRecoverySnapshot()
}

async function redirectToPaymentResult(state: PaymentRecoverySnapshot): Promise<void> {
  const query: Record<string, string | undefined> = {}
  if (state.orderId > 0) {
    query.order_id = String(state.orderId)
  }
  if (state.outTradeNo) {
    query.out_trade_no = state.outTradeNo
  }
  if (state.resumeToken) {
    query.resume_token = state.resumeToken
  }
  await router.push({
    path: '/payment/result',
    query,
  })
}

function buildWechatOAuthAuthorizeUrl(
  authorizeUrl: string,
  context: { paymentType: string; orderType: OrderType; planId?: number; orderAmount: number },
): string {
  const normalizedUrl = authorizeUrl.trim()
  if (!normalizedUrl || typeof window === 'undefined') {
    return normalizedUrl
  }

  try {
    const targetUrl = new URL(normalizedUrl, window.location.origin)
    const redirectPath = targetUrl.searchParams.get('redirect') || '/purchase'
    const redirectUrl = new URL(redirectPath, window.location.origin)
    const paymentType = normalizeVisibleMethod(context.paymentType) || context.paymentType.trim() || 'wxpay'

    redirectUrl.searchParams.set('payment_type', paymentType)
    redirectUrl.searchParams.set('order_type', context.orderType)
    if (resetQuote.value) {
      redirectUrl.searchParams.set('reset_subscription', String(resetQuote.value.subscription_id))
      targetUrl.searchParams.set('subscription_reset_id', String(resetQuote.value.subscription_id))
    }

    if (context.planId) {
      redirectUrl.searchParams.set('plan_id', String(context.planId))
    } else {
      redirectUrl.searchParams.delete('plan_id')
    }

    if (context.orderAmount > 0) {
      redirectUrl.searchParams.set('amount', String(context.orderAmount))
    } else {
      redirectUrl.searchParams.delete('amount')
    }

    targetUrl.searchParams.set('redirect', `${redirectUrl.pathname}${redirectUrl.search}`)
    return targetUrl.toString()
  } catch {
    return normalizedUrl
  }
}

function onPaymentDone() {
  if (resetRequested.value) {
    router.push('/subscriptions')
    return
  }
  const wasSubscription = paymentState.value.orderType === 'subscription'
  resetPayment()
  selectedPlan.value = null
  if (wasSubscription) {
    subscriptionStore.fetchActiveSubscriptions(true).catch(() => {})
  }
}

async function onPaymentSuccess() {
  const completedPayment = { ...paymentState.value }
  removeRecoverySnapshot()
  authStore.refreshUser()
  if (paymentState.value.orderType === 'subscription') {
    subscriptionStore.fetchActiveSubscriptions(true).catch(() => {})
  }
  await redirectToPaymentResult(completedPayment)
}

function onPaymentSettled() {
  removeRecoverySnapshot()
}

// All checkout data from single API call
const checkout = ref<CheckoutInfoResponse>({
  methods: {}, global_min: 0, global_max: 0,
  plans: [], balance_disabled: false, balance_recharge_multiplier: 1.1, subscription_usd_to_cny_rate: 0, recharge_fee_rate: 0, help_text: '', help_image_url: '', stripe_publishable_key: '', recharge_bonus: { enabled: false, tiers: [] }, recharge_lottery: { enabled: false, threshold: 10, prizes: [] },
})

const tabs = computed(() => {
  const result: { key: 'recharge' | 'subscription'; label: string }[] = []
  if (!checkout.value.balance_disabled) result.push({ key: 'recharge', label: t('payment.tabTopUp') })
  result.push({ key: 'subscription', label: t('payment.tabSubscribe') })
  return result
})

const visibleMethods = computed(() => getVisibleMethods(checkout.value.methods))
const enabledMethods = computed(() => Object.keys(visibleMethods.value))
const validAmount = computed(() => amount.value ?? 0)
const balanceRechargeMultiplier = computed(() => {
  const multiplier = checkout.value.balance_recharge_multiplier
  return Number.isFinite(multiplier) && multiplier > 0 ? multiplier : 1.1
})
// 订阅 CNY 换算汇率（1 USD = X CNY）。0 = 未配置，订阅保持 price 直付（与后端 opt-in 条件严格镜像）。
const subscriptionUsdToCnyRate = computed(() => {
  const rate = checkout.value.subscription_usd_to_cny_rate
  return Number.isFinite(rate) && rate > 0 ? rate : 0
})
const creditedAmount = computed(() => Math.round((validAmount.value * balanceRechargeMultiplier.value) * 100) / 100)
const rechargeBonus = computed(() => {
  if (!checkout.value.recharge_bonus?.enabled) return 0
  return checkout.value.recharge_bonus.tiers.reduce((bonus, tier) => validAmount.value >= tier.threshold ? tier.bonus : bonus, 0)
})

const subscriptionGroups = computed(() => groupSubscriptionPlans(checkout.value.plans))
const selectedCategory = ref<SubscriptionCategoryKey | null>(null)
const activeCategoryGroup = computed(() => subscriptionGroups.value.find(group => group.key === selectedCategory.value) ?? subscriptionGroups.value[0])
const activeCategory = computed(() => activeCategoryGroup.value?.key)

function handleCategoryKeydown(event: KeyboardEvent, key: SubscriptionCategoryKey) {
  const categories = subscriptionGroups.value
  const index = categories.findIndex(category => category.key === key)
  let next = index
  if (event.key === 'ArrowRight') next = (index + 1) % categories.length
  else if (event.key === 'ArrowLeft') next = (index - 1 + categories.length) % categories.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = categories.length - 1
  else return
  event.preventDefault()
  selectedCategory.value = categories[next].key
  const button = document.getElementById(`subscription-tab-${categories[next].key}`)
  button?.focus({ preventScroll: true })
  button?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
}

// Use up to four columns on wide screens to keep the common plan set on one row.
function planGridClass(n: number): string {
  if (n <= 2) return 'grid grid-cols-1 gap-5 sm:grid-cols-2'
  if (n === 3) return 'grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3'
  return 'grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4'
}

// Check if an amount fits a method's [min, max]. 0 = no limit.
function amountFitsMethod(amt: number, methodType: string): boolean {
  if (amt <= 0) return true
  const ml = visibleMethods.value[methodType]
  if (!ml) return false
  if (ml.single_min > 0 && amt < ml.single_min) return false
  if (ml.single_max > 0 && amt > ml.single_max) return false
  return true
}

// Visible methods decide the amount range shown to users.
const globalMinAmount = computed(() => {
  const limits = Object.values(visibleMethods.value)
  if (limits.length === 0) return 0
  if (limits.some(limit => limit.single_min <= 0)) return 0
  return Math.min(...limits.map(limit => limit.single_min))
})
const globalMaxAmount = computed(() => {
  const limits = Object.values(visibleMethods.value)
  if (limits.length === 0) return 0
  if (limits.some(limit => limit.single_max <= 0)) return 0
  return Math.max(...limits.map(limit => limit.single_max))
})

// Selected method's limits (for validation and error messages)
const selectedLimit = computed(() => visibleMethods.value[selectedMethod.value])
const selectedCurrency = computed(() => normalizePaymentCurrency(selectedLimit.value?.currency))
const localeCode = computed(() => {
  const raw = i18n.locale as unknown
  if (typeof raw === 'string') return raw
  if (raw && typeof raw === 'object' && 'value' in raw) {
    return String((raw as { value?: string }).value || '')
  }
  return undefined
})

function currencyFractionDigits(currency: string): number {
  try {
    return new Intl.NumberFormat(undefined, {
      style: 'currency',
      currency,
    }).resolvedOptions().maximumFractionDigits ?? 2
  } catch {
    return 2
  }
}

function roundPaymentAmount(value: number, currency: string): number {
  if (!Number.isFinite(value)) return 0
  const factor = 10 ** currencyFractionDigits(currency)
  return Math.round(value * factor) / factor
}

function ceilPaymentAmount(value: number, currency: string): number {
  if (!Number.isFinite(value)) return 0
  const factor = 10 ** currencyFractionDigits(currency)
  return Math.ceil(value * factor) / factor
}

function subscriptionPaymentAmountForCurrency(value: number, currency: string): number {
  const rate = subscriptionUsdToCnyRate.value
  if (rate <= 0 || currency !== DEFAULT_PAYMENT_CURRENCY) return roundPaymentAmount(value, currency)
  return roundPaymentAmount(value * rate, currency)
}

function formatSelectedPaymentAmount(value: number): string {
  return formatPaymentAmount(value, selectedCurrency.value, localeCode.value)
}

function formatSelectedSubscriptionPaymentAmount(value: number): string {
  return formatSelectedPaymentAmount(subscriptionPaymentAmountForCurrency(value, selectedCurrency.value))
}

const methodOptions = computed<PaymentMethodOption[]>(() =>
  enabledMethods.value.map((type) => {
    const ml = visibleMethods.value[type]
    return {
      type,
      display_name: ml?.display_name,
      fee_rate: ml?.fee_rate ?? 0,
      available: ml?.available !== false && amountFitsMethod(validAmount.value, type),
    }
  })
)

const feeRate = computed(() => checkout.value?.recharge_fee_rate ?? 0)
const feeAmount = computed(() =>
  feeRate.value > 0 && validAmount.value > 0
    ? Math.ceil(((validAmount.value * feeRate.value) / 100) * 100) / 100
    : 0
)
const totalAmount = computed(() =>
  feeRate.value > 0 && validAmount.value > 0
    ? Math.round((validAmount.value + feeAmount.value) * 100) / 100
    : validAmount.value
)

const amountError = computed(() => {
  if (validAmount.value <= 0) return ''
  // No method can handle this amount
  if (!enabledMethods.value.some((m) => amountFitsMethod(validAmount.value, m))) {
    return t('payment.amountNoMethod')
  }
  // Selected method can't handle this amount (but others can)
  const ml = selectedLimit.value
  if (ml) {
    if (ml.single_min > 0 && validAmount.value < ml.single_min) return t('payment.amountTooLow', { min: formatSelectedPaymentAmount(ml.single_min) })
    if (ml.single_max > 0 && validAmount.value > ml.single_max) return t('payment.amountTooHigh', { max: formatSelectedPaymentAmount(ml.single_max) })
  }
  return ''
})

const canSubmit = computed(() =>
  validAmount.value > 0
    && amountFitsMethod(validAmount.value, selectedMethod.value)
    && selectedLimit.value?.available !== false
)

const subPaymentAmount = computed(() => {
  const price = selectedPlan.value?.price ?? 0
  return subscriptionPaymentAmountForCurrency(price, selectedCurrency.value)
})

const subFeeAmount = computed(() => {
  if (feeRate.value <= 0 || subPaymentAmount.value <= 0) return 0
  return ceilPaymentAmount((subPaymentAmount.value * feeRate.value) / 100, selectedCurrency.value)
})

const subTotalAmount = computed(() => {
  if (feeRate.value <= 0 || subPaymentAmount.value <= 0) return subPaymentAmount.value
  return roundPaymentAmount(subPaymentAmount.value + subFeeAmount.value, selectedCurrency.value)
})

function subscriptionTotalAmountForCurrency(value: number, currency: string): number {
  const paymentAmount = subscriptionPaymentAmountForCurrency(value, currency)
  if (feeRate.value <= 0 || paymentAmount <= 0) return paymentAmount
  const fee = ceilPaymentAmount((paymentAmount * feeRate.value) / 100, currency)
  return roundPaymentAmount(paymentAmount + fee, currency)
}

// Subscription-specific: method options based on gateway pay amount
const subMethodOptions = computed<PaymentMethodOption[]>(() => {
  const price = selectedPlan.value?.price ?? 0
  return enabledMethods.value.map((type) => {
    const ml = visibleMethods.value[type]
    const currency = normalizePaymentCurrency(ml?.currency)
    return {
      type,
      display_name: ml?.display_name,
      fee_rate: ml?.fee_rate ?? 0,
      available: ml?.available !== false && amountFitsMethod(subscriptionTotalAmountForCurrency(price, currency), type),
    }
  })
})

const canSubmitSubscription = computed(() =>
  selectedPlan.value !== null
    && (!resetRequested.value || resetQuote.value !== null)
    && amountFitsMethod(subTotalAmount.value, selectedMethod.value)
    && selectedLimit.value?.available !== false
)

// Auto-switch to first available method when current selection can't handle the amount
watch(() => [validAmount.value, selectedMethod.value] as const, ([amt, method]) => {
  if (amt <= 0 || amountFitsMethod(amt, method)) return
  const available = enabledMethods.value.find((m) => amountFitsMethod(amt, m))
  if (available) selectedMethod.value = available
})

// Payment button class: follows selected payment method color
const paymentButtonClass = computed(() => {
  const m = selectedMethod.value
  if (!m) return 'btn-primary'
  if (isBuiltInAlipayMethod(m)) return 'btn-alipay'
  if (isBuiltInWxpayMethod(m)) return 'btn-wxpay'
  if (m === 'stripe') return 'btn-stripe'
  if (m === 'airwallex') return 'btn-airwallex'
  return 'btn-primary'
})

// Subscription confirm: platform accent colors (clean card, no gradient)
const planBadgeClass = computed(() => platformBadgeClass(selectedPlan.value?.group_platform || ''))
const planTextClass = computed(() => platformTextClass(selectedPlan.value?.group_platform || ''))

// Renewal modal state
const showRenewalModal = ref(false)
const renewGroupId = ref<number | null>(null)
const renewalPlans = computed(() => {
  if (renewGroupId.value == null) return []
  return checkout.value.plans.filter(p => p.group_id === renewGroupId.value)
})

const planValiditySuffix = computed(() => {
  if (!selectedPlan.value) return ''
  return validitySuffixOf(selectedPlan.value, t)
})

function planHasPeakRate(plan: SubscriptionPlan): boolean {
  return hasPeakRate(plan)
}

function planPeakRateLabel(plan: SubscriptionPlan): string {
  return formatPeakRateWindow(plan, serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset))
}

const pendingRenewalPlan = ref<SubscriptionPlan | null>(null)
const renewalChoiceError = ref('')
const pendingRenewalSubscription = computed(() => activeSubscriptions.value.find(sub => sub.group_id === pendingRenewalPlan.value?.group_id))

async function selectPlan(plan: SubscriptionPlan) {
  if (submitting.value) return
  resetQuote.value = null
  errorMessage.value = ''
  submitting.value = true
  try {
    await subscriptionStore.fetchActiveSubscriptions(true)
    if (activeSubscriptions.value.some(sub => sub.group_id === plan.group_id)) {
      renewalChoiceError.value = ''
      pendingRenewalPlan.value = plan
      return
    }
    selectedPlan.value = plan
  } catch (err: unknown) {
    errorMessage.value = extractApiErrorMessage(err, t('subscriptionAction.loadFailed'))
    appStore.showError(errorMessage.value)
  } finally {
    submitting.value = false
  }
}

async function confirmRenewalAction(action: 'extend' | 'reset') {
  const plan = pendingRenewalPlan.value
  const sub = pendingRenewalSubscription.value
  if (!plan || submitting.value) return
  if (action === 'extend') {
    resetQuote.value = null
    selectedPlan.value = plan
    pendingRenewalPlan.value = null
    return
  }
  if (!sub) {
    renewalChoiceError.value = t('userSubscriptions.resetUnavailable')
    return
  }
  submitting.value = true
  renewalChoiceError.value = ''
  try {
    let response = await paymentAPI.getSubscriptionResetQuote(sub.id)
    if (response.data.plan_ids?.includes(plan.id)) {
      response = await paymentAPI.getSubscriptionResetQuote(sub.id, plan.id)
    }
    applyResetQuote(response.data)
    await router.replace({ path: '/purchase', query: { tab: 'subscription', reset_subscription: String(sub.id) } })
    pendingRenewalPlan.value = null
  } catch (err: unknown) {
    renewalChoiceError.value = extractI18nErrorMessage(err, t, 'payment.errors', t('userSubscriptions.resetUnavailable'))
  } finally {
    submitting.value = false
  }
}

function applyResetQuote(quote: SubscriptionResetQuote) {
  resetQuote.value = quote
  if (quote.plan_ids?.length && !quote.plan_id) {
    if (!resetPlanChoices.value.length) throw new Error(t('userSubscriptions.resetUnavailable'))
    return
  }
  const plan = checkout.value.plans.find(plan => plan.id === quote.plan_id && plan.group_id === quote.group_id)
  if (!plan) throw new Error(t('userSubscriptions.resetUnavailable'))
  selectedPlan.value = { ...plan, price: quote.price, validity_days: quote.validity_days, validity_unit: 'day' }
}

async function chooseResetPlan(plan: SubscriptionPlan) {
  if (submitting.value) return
  submitting.value = true
  errorMessage.value = ''
  try {
    const response = await paymentAPI.getSubscriptionResetQuote(Number(route.query.reset_subscription), plan.id)
    applyResetQuote(response.data)
  } catch (err: unknown) {
    errorMessage.value = extractI18nErrorMessage(err, t, 'payment.errors', t('userSubscriptions.resetUnavailable'))
    appStore.showError(errorMessage.value)
  } finally {
    submitting.value = false
  }
}

function selectPlanFromModal(plan: SubscriptionPlan) {
  showRenewalModal.value = false
  renewGroupId.value = null
  selectPlan(plan)
}

function closeRenewalModal() {
  showRenewalModal.value = false
  renewGroupId.value = null
}

async function handleSubmitRecharge() {
  if (!canSubmit.value || submitting.value) return
  await createOrder(validAmount.value, 'balance')
}

async function confirmSubscribe() {
  if (!selectedPlan.value || submitting.value) return
  if (resetRequested.value && !resetQuote.value) return
  await createOrder(selectedPlan.value.price, 'subscription', selectedPlan.value.id)
}

async function createOrder(orderAmount: number, orderType: OrderType, planId?: number, options: CreateOrderOptions = {}) {
  submitting.value = true
  errorMessage.value = ''
  errorHintMessage.value = ''
  const requestType = normalizeVisibleMethod(options.paymentType || selectedMethod.value) || options.paymentType || selectedMethod.value
  try {
    const payload = buildCreateOrderPayload({
      amount: orderAmount,
      paymentType: requestType,
      orderType,
      planId,
      subscriptionResetId: orderType === 'subscription' ? resetQuote.value?.subscription_id : undefined,
      origin: typeof window !== 'undefined' ? window.location.origin : '',
      isMobile: isMobileDevice(),
      isWechatBrowser: typeof window !== 'undefined' && /MicroMessenger/i.test(window.navigator.userAgent),
      forceQRCode: !!(checkout.value.alipay_force_qrcode && normalizeVisibleMethod(requestType) === 'alipay'),
      mobilePrecreateDeepLink: checkout.value.alipay_mobile_precreate_deep_link === true,
    })
    if (options.openid) {
      payload.openid = options.openid
    }
    if (options.wechatResumeToken) {
      payload.wechat_resume_token = options.wechatResumeToken
    }

    const result = await paymentStore.createOrder(payload) as CreateOrderResult & { resume_token?: string }
    const openWindow = (url: string) => {
      const win = window.open(url, 'paymentPopup', getPaymentPopupFeatures())
      if (!win || win.closed) {
        window.location.href = url
      }
    }
    const visibleMethod = normalizeVisibleMethod(requestType) || requestType
    // When user clicks the dedicated Stripe button, leave method blank so the
    // landing page renders Stripe's full Payment Element (card/link/alipay/wxpay).
    const stripeMethod = visibleMethod === 'stripe'
      ? ''
      : visibleMethod === 'wxpay' ? 'wechat_pay' : 'alipay'
    const stripeRouteUrl = result.client_secret && visibleMethod !== 'airwallex'
      ? router.resolve({
        path: '/payment/stripe',
        query: {
          order_id: String(result.order_id),
          client_secret: result.client_secret,
          method: stripeMethod || undefined,
          resume_token: result.resume_token || undefined,
        },
      }).href
      : ''
    const airwallexRouteUrl = result.client_secret && result.intent_id
      ? router.resolve({
        path: '/payment/airwallex',
        query: {
          order_id: String(result.order_id),
          out_trade_no: result.out_trade_no || undefined,
          resume_token: result.resume_token || undefined,
        },
      }).href
      : ''
    const decision = decidePaymentLaunch(result, {
      visibleMethod,
      orderType,
      subscriptionResetId: resetQuote.value?.subscription_id,
      isMobile: isMobileDevice(),
      isWechatBrowser: typeof window !== 'undefined' && /MicroMessenger/i.test(window.navigator.userAgent),
      forceQRCode: !!(checkout.value.alipay_force_qrcode && visibleMethod === 'alipay'),
      mobilePrecreateDeepLink: checkout.value.alipay_mobile_precreate_deep_link === true,
      stripePopupUrl: stripeRouteUrl,
      stripeRouteUrl,
      airwallexRouteUrl,
    })

    if (decision.kind === 'wechat_oauth' && decision.oauth?.authorize_url) {
      window.location.href = buildWechatOAuthAuthorizeUrl(decision.oauth.authorize_url, {
        paymentType: visibleMethod,
        orderType,
        planId,
        orderAmount,
      })
      return
    }

    if (decision.kind === 'unhandled') {
      applyScenarioError({ reason: 'UNHANDLED_PAYMENT_SCENARIO' }, visibleMethod)
      return
    }

    paymentState.value = decision.paymentState
    paymentPhase.value = 'paying'
    persistRecoverySnapshot(decision.recovery)

    if (decision.kind === 'stripe_popup') {
      openWindow(decision.paymentState.payUrl)
      return
    }
    if (decision.kind === 'stripe_route') {
      window.location.href = decision.paymentState.payUrl
      return
    }
    if (decision.kind === 'airwallex_route') {
      window.location.href = decision.paymentState.payUrl
      return
    }
    if (decision.kind === 'wechat_jsapi' && decision.jsapi) {
      try {
        const jsapiResult = await invokeWechatJsapiPayment(decision.jsapi as Record<string, unknown>)
        const errMsg = String(jsapiResult.err_msg || '').toLowerCase()
        if (errMsg.includes('cancel')) {
          appStore.showInfo(t('payment.qr.cancelled'))
          resetPayment()
        } else if (errMsg && !errMsg.includes('ok')) {
          resetPayment()
          const fallbackApplied = await attemptMobileQrFallback(
            { reason: 'WECHAT_JSAPI_FAILED', message: errMsg },
            {
              orderAmount,
              orderType,
              planId,
              paymentType: visibleMethod,
              attempted: options.mobileQrFallbackAttempted === true,
            },
          )
          if (!fallbackApplied) {
            applyScenarioError({ reason: 'WECHAT_JSAPI_FAILED', message: errMsg }, visibleMethod)
          }
        } else {
          const resultState = { ...decision.paymentState }
          resetPayment()
          await redirectToPaymentResult(resultState)
        }
      } catch (err: unknown) {
        resetPayment()
        const fallbackApplied = await attemptMobileQrFallback(err, {
          orderAmount,
          orderType,
          planId,
          paymentType: visibleMethod,
          attempted: options.mobileQrFallbackAttempted === true,
        })
        if (!fallbackApplied) {
          throw err
        }
      }
      return
    }
    if (decision.kind === 'redirect_waiting' && decision.paymentState.payUrl) {
      if (isMobileDevice()) {
        window.location.href = decision.paymentState.payUrl
        return
      }
      openWindow(decision.paymentState.payUrl)
    }
  } catch (err: unknown) {
    const apiErr = err as Record<string, unknown>
    if (apiErr.reason === 'TOO_MANY_PENDING') {
      const metadata = apiErr.metadata as Record<string, unknown> | undefined
      errorMessage.value = t('payment.errors.tooManyPending', { max: metadata?.max || '' })
      errorHintMessage.value = ''
    } else if (apiErr.reason === 'CANCEL_RATE_LIMITED') {
      errorMessage.value = t('payment.errors.cancelRateLimited')
      errorHintMessage.value = ''
    } else if (await attemptMobileQrFallback(err, {
      orderAmount,
      orderType,
      planId,
      paymentType: requestType,
      attempted: options.mobileQrFallbackAttempted === true,
    })) {
      return
    } else {
      const handled = applyScenarioError(
        err,
        normalizeVisibleMethod(options.paymentType || selectedMethod.value) || selectedMethod.value,
      )
      if (!handled) {
        errorMessage.value = extractI18nErrorMessage(err, t, 'payment.errors', extractApiErrorMessage(err, t('payment.result.failed')))
        errorHintMessage.value = ''
      }
      if (handled) {
        return
      }
    }
    appStore.showError(buildPaymentErrorToastMessage(errorMessage.value, errorHintMessage.value))
  } finally {
    submitting.value = false
  }
}

interface MobileQrFallbackContext {
  orderAmount: number
  orderType: OrderType
  planId?: number
  paymentType: string
  attempted: boolean
}

function shouldFallbackToDesktopQr(err: unknown, paymentMethod: string, attempted: boolean): boolean {
  if (attempted || !isMobileDevice()) {
    return false
  }

  const normalizedMethod = normalizeVisibleMethod(paymentMethod) || paymentMethod
  const reason = typeof err === 'object' && err && 'reason' in err && typeof err.reason === 'string'
    ? err.reason
    : ''
  const message = err instanceof Error
    ? err.message
    : (typeof err === 'object' && err && 'message' in err && typeof err.message === 'string'
      ? err.message
      : '')
  const normalizedMessage = message.toLowerCase()

  if (normalizedMethod === 'wxpay') {
    return reason === 'WECHAT_H5_NOT_AUTHORIZED'
      || reason === 'WECHAT_PAYMENT_MP_NOT_CONFIGURED'
      || reason === 'WECHAT_JSAPI_FAILED'
      || reason === 'PAYMENT_GATEWAY_ERROR'
      || reason === 'UNHANDLED_PAYMENT_SCENARIO'
      || normalizedMessage.includes('weixinjsbridge is unavailable')
      || normalizedMessage.includes('wechat_jsapi_unavailable')
  }

  if (normalizedMethod === 'alipay') {
    return reason === 'PAYMENT_GATEWAY_ERROR' || reason === 'UNHANDLED_PAYMENT_SCENARIO'
  }

  return false
}

async function attemptMobileQrFallback(err: unknown, context: MobileQrFallbackContext): Promise<boolean> {
  if (!shouldFallbackToDesktopQr(err, context.paymentType, context.attempted)) {
    return false
  }

  try {
    const visibleMethod = normalizeVisibleMethod(context.paymentType) || context.paymentType
    const payload = buildCreateOrderPayload({
      amount: context.orderAmount,
      paymentType: visibleMethod,
      orderType: context.orderType,
      planId: context.planId,
      subscriptionResetId: context.orderType === 'subscription' ? resetQuote.value?.subscription_id : undefined,
      origin: typeof window !== 'undefined' ? window.location.origin : '',
      isMobile: false,
      isWechatBrowser: false,
    })
    const result = await paymentStore.createOrder(payload) as CreateOrderResult & { resume_token?: string }
    const stripeMethod = visibleMethod === 'wxpay' ? 'wechat_pay' : 'alipay'
    const stripeRouteUrl = result.client_secret
      ? router.resolve({
        path: '/payment/stripe',
        query: {
          order_id: String(result.order_id),
          client_secret: result.client_secret,
          method: stripeMethod,
          resume_token: result.resume_token || undefined,
        },
      }).href
      : ''
    const decision = decidePaymentLaunch(result, {
      visibleMethod,
      orderType: context.orderType,
      subscriptionResetId: resetQuote.value?.subscription_id,
      isMobile: false,
      isWechatBrowser: false,
      stripePopupUrl: stripeRouteUrl,
      stripeRouteUrl,
    })

    if (decision.kind !== 'qr_waiting' || !decision.paymentState.qrCode) {
      return false
    }

    errorMessage.value = ''
    errorHintMessage.value = ''
    paymentState.value = decision.paymentState
    paymentPhase.value = 'paying'
    persistRecoverySnapshot(decision.recovery)
    appStore.showWarning(t('payment.errors.mobilePaymentFallbackToQr'))
    return true
  } catch {
    return false
  }
}

function applyScenarioError(err: unknown, paymentMethod: string): boolean {
  const descriptor = describePaymentScenarioError(err, {
    paymentMethod,
    isMobile: isMobileDevice(),
    isWechatBrowser: typeof window !== 'undefined' && /MicroMessenger/i.test(window.navigator.userAgent),
  })
  if (!descriptor) {
    errorMessage.value = ''
    errorHintMessage.value = ''
    return false
  }
  errorMessage.value = t(descriptor.messageKey)
  errorHintMessage.value = descriptor.hintKey ? t(descriptor.hintKey) : ''
  appStore.showError(buildPaymentErrorToastMessage(errorMessage.value, errorHintMessage.value))
  return true
}

async function resumeWechatPaymentFromQuery() {
  const resume = parseWechatResumeRoute(route.query, checkout.value.plans, validAmount.value)
  if (!resume) {
    return
  }

  selectedMethod.value = resume.paymentType
  if (resume.orderType === 'balance' && resume.orderAmount > 0) {
    amount.value = resume.orderAmount
  }
  if (resume.orderType === 'subscription' && resume.planId && !resetQuote.value) {
    selectedPlan.value = checkout.value.plans.find(plan => plan.id === resume.planId) ?? null
  }
  if (resume.orderType === 'subscription' && resume.planId && resetRequested.value && resetQuote.value?.plan_id !== resume.planId) {
    const response = await paymentAPI.getSubscriptionResetQuote(Number(route.query.reset_subscription), resume.planId)
    applyResetQuote(response.data)
  }

  await router.replace({ path: route.path, query: stripWechatResumeQuery(route.query) })

  if (resume.wechatResumeToken) {
    await createOrder(0, resume.orderType, resume.planId, {
      wechatResumeToken: resume.wechatResumeToken,
      paymentType: resume.paymentType,
      isResume: true,
    })
    return
  }

  if (resume.orderAmount > 0 && resume.openid) {
    await createOrder(resume.orderAmount, resume.orderType, resume.planId, {
      openid: resume.openid,
      paymentType: resume.paymentType,
      isResume: true,
    })
  }
}

const checkoutLoadError = ref('')

async function initializePaymentPage() {
  loading.value = true
  checkoutLoadError.value = ''
  errorMessage.value = ''
  let checkoutLoaded = false
  try {
    const res = await paymentAPI.getCheckoutInfo()
    checkout.value = res.data
    checkoutLoaded = true
    if (enabledMethods.value.length) {
      const order: readonly string[] = METHOD_ORDER
      const sorted = [...enabledMethods.value].sort((a, b) => {
        const ai = order.indexOf(a)
        const bi = order.indexOf(b)
        return (ai === -1 ? 999 : ai) - (bi === -1 ? 999 : bi)
      })
      selectedMethod.value = sorted[0]
    }
    if (typeof window !== 'undefined') {
      if (hasWechatResumeQuery(route.query)) {
        removeRecoverySnapshot()
      }
      const routeResumeToken = typeof route.query.resume_token === 'string'
        ? route.query.resume_token
        : typeof route.query.wechat_resume_token === 'string'
          ? route.query.wechat_resume_token
          : undefined
      const restored = readPaymentRecoverySnapshot(
        window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY),
        { resumeToken: routeResumeToken, subscriptionResetId: resetRequested.value ? Number(route.query.reset_subscription) : undefined },
      )
      if (restored) {
        paymentState.value = restored
        paymentPhase.value = 'paying'
        const restoredMethod = normalizeVisibleMethod(restored.paymentType)
          || (visibleMethods.value[restored.paymentType] ? restored.paymentType : '')
        if (restoredMethod) {
          selectedMethod.value = restoredMethod
        }
      } else {
        removeRecoverySnapshot()
      }
    }
    if (resetRequested.value) {
      activeTab.value = 'subscription'
      const resetID = Number(route.query.reset_subscription)
      if (!Number.isSafeInteger(resetID) || resetID <= 0) throw new Error(t('userSubscriptions.resetUnavailable'))
      const response = await paymentAPI.getSubscriptionResetQuote(resetID)
      applyResetQuote(response.data)
    }
    await resumeWechatPaymentFromQuery()
    if (checkout.value.balance_disabled) {
      activeTab.value = 'subscription'
    }
    // Handle renewal navigation: ?tab=subscription&group=123
    if (route.query.tab === 'subscription') {
      activeTab.value = 'subscription'
      if (route.query.group && !resetRequested.value) {
        const groupId = Number(route.query.group)
        const groupPlans = checkout.value.plans.filter(p => p.group_id === groupId)
        if (groupPlans.length === 1) {
          await selectPlan(groupPlans[0])
        } else if (groupPlans.length > 1) {
          renewGroupId.value = groupId
          showRenewalModal.value = true
        }
      }
    }
  } catch (err: unknown) {
    errorMessage.value = extractI18nErrorMessage(err, t, 'payment.errors', resetRequested.value ? t('userSubscriptions.resetUnavailable') : t('common.error'))
    if (!checkoutLoaded) checkoutLoadError.value = errorMessage.value
    appStore.showError(errorMessage.value)
  }
  finally { loading.value = false }
  // Fetch active subscriptions (uses cache, non-blocking)
  subscriptionStore.fetchActiveSubscriptions().catch(() => {})
}

onMounted(initializePaymentPage)
</script>

<style scoped>
.recharge-backdrop {
  --recharge-line: rgb(168 117 66 / 0.12);
  position: absolute;
  z-index: -1;
  inset: -1rem 0 -1.25rem;
  overflow: hidden;
  background:
    radial-gradient(ellipse 50% 100% at 50% 0, transparent 96%, var(--recharge-line) 99%, transparent) 0 0 / 168px 49px,
    radial-gradient(ellipse 50% 100% at 50% 100%, transparent 96%, var(--recharge-line) 99%, transparent) 84px 0 / 168px 49px,
    radial-gradient(ellipse at 25% 34%, rgb(244 216 175 / 0.18), transparent 72%);
  mask-image: linear-gradient(transparent, #000 9%, #000 90%, transparent);
  pointer-events: none;
}

:global(.dark) .recharge-backdrop {
  --recharge-line: rgb(237 189 119 / 0.14);
  opacity: 0.64;
}

.recharge-currency {
  position: absolute;
  display: grid;
  place-items: center;
  border: 3px double currentColor;
  color: #a7662d;
  font: 700 1.05rem/1 Georgia, serif;
  opacity: 0.42;
}

.recharge-currency--note {
  width: 3.3rem;
  height: 1.65rem;
  border-radius: 0.125rem;
}

.recharge-currency--coin {
  width: 2.35rem;
  height: 2.35rem;
  border-radius: 50%;
}

.recharge-currency:nth-child(1) { top: 9%; left: 8%; transform: rotate(-25deg); }
.recharge-currency:nth-child(2) { top: 15%; left: 37%; color: #208879; transform: rotate(28deg); }
.recharge-currency:nth-child(3) { top: 43%; left: 0; color: #748196; transform: rotate(68deg); }
.recharge-currency:nth-child(4) { bottom: 14%; left: 39%; transform: rotate(-18deg); }
.recharge-currency:nth-child(5) { bottom: 7%; left: 7%; color: #208879; transform: rotate(24deg); }
.recharge-currency:nth-child(6) { top: 15%; right: 8%; transform: rotate(-19deg); }

.recharge-layout {
  display: grid;
  align-items: start;
  gap: clamp(1rem, 3.5vw, 3.5rem);
}

@media (min-width: 72rem) {
  .recharge-layout {
    grid-template-columns: minmax(0, 0.84fr) minmax(0, 1.16fr);
    align-items: center;
    padding-block: clamp(2rem, 4vw, 4.5rem) 2rem;
  }
}

.recharge-methods :deep(> label) {
  margin-bottom: 0.625rem;
  color: inherit;
  font-size: 1rem;
  font-weight: 600;
}

.recharge-methods :deep([data-testid='payment-method-grid']) {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 7rem), 1fr));
  gap: 0.5rem;
}

.recharge-submit:disabled {
  opacity: 1;
  box-shadow: none;
  background: #686d77 !important;
}
</style>
