<template>
  <AppLayout>
    <div class="space-y-4">
      <RechargeSubscriptionRewardAdmin :groups="groups" :plans="plans" />
      <section v-if="bonusConsumptionRate !== null" class="rounded-lg border border-sky-200 bg-sky-50/50 p-5 shadow-sm dark:border-sky-900/50 dark:bg-dark-800">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h2 class="text-base font-semibold text-sky-800 dark:text-sky-200">{{ t('payment.activities.bonusConsumptionRateTitle') }}</h2>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('payment.activities.bonusConsumptionRateHint') }}</p>
          </div>
          <button type="button" class="btn btn-primary text-sm" :disabled="bonusConsumptionRateSaving" @click="saveBonusConsumptionRate">{{ bonusConsumptionRateSaving ? t('common.processing') : t('payment.activities.bonusConsumptionRateSave') }}</button>
        </div>
        <div class="mt-4 max-w-xs">
          <label class="text-xs font-medium text-gray-600 dark:text-gray-300">{{ t('payment.activities.bonusConsumptionRate') }}</label>
          <input v-model.number="bonusConsumptionRate" type="number" min="0.01" step="0.01" class="mt-1 w-full rounded-md border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 outline-none focus:border-sky-500 focus:ring-1 focus:ring-sky-500 dark:border-dark-600 dark:bg-dark-900 dark:text-white" />
        </div>
      </section>
      <section v-if="lotteryConfig" class="rounded-lg border border-[#c9dfd2] bg-[#faf5eb] p-5 shadow-sm dark:border-[#4a6a5d] dark:bg-dark-800">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h2 class="text-base font-semibold text-[#426b5c] dark:text-[#a8d5ba]">{{ t('payment.lottery.adminTitle') }}</h2>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('payment.lottery.adminHint') }}</p>
          </div>
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-200">
            <input v-model="lotteryConfig.enabled" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-[#639d8c] focus:ring-[#639d8c]" />
            {{ t('payment.lottery.enabled') }}
          </label>
        </div>
        <div class="mt-4 max-w-xs">
          <label class="text-xs font-medium text-gray-600 dark:text-gray-300">{{ t('payment.lottery.threshold') }}</label>
          <input v-model.number="lotteryConfig.threshold" type="number" min="0.01" step="0.01" class="mt-1 w-full rounded-md border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 outline-none focus:border-[#639d8c] focus:ring-1 focus:ring-[#639d8c] dark:border-dark-600 dark:bg-dark-900 dark:text-white" />
        </div>
        <div class="mt-5 overflow-x-auto">
          <table class="w-full min-w-[420px] text-left text-sm">
            <thead class="text-xs text-gray-500 dark:text-gray-400">
              <tr><th class="pb-2">{{ t('payment.lottery.prizeAmount') }}</th><th class="pb-2">{{ t('payment.lottery.probability') }}</th><th class="pb-2"></th></tr>
            </thead>
            <tbody>
              <tr v-for="(prize, index) in lotteryConfig.prizes" :key="index">
                <td class="pb-2 pr-3"><input v-model.number="prize.amount" type="number" min="0.01" step="0.01" class="w-full rounded-md border border-gray-300 bg-white px-3 py-2 text-sm dark:border-dark-600 dark:bg-dark-900" /></td>
                <td class="pb-2 pr-3"><input v-model.number="prize.probability" type="number" min="0.01" max="100" step="0.01" class="w-full rounded-md border border-gray-300 bg-white px-3 py-2 text-sm dark:border-dark-600 dark:bg-dark-900" /></td>
                <td class="pb-2"><button type="button" class="rounded-md p-2 text-gray-400 hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-900/20" :title="t('common.delete')" @click="removeLotteryPrize(index)"><Icon name="trash" size="sm" /></button></td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="mt-2 flex flex-wrap items-center justify-between gap-3">
          <button type="button" class="btn btn-secondary text-sm" @click="addLotteryPrize"><Icon name="plus" size="sm" />{{ t('payment.lottery.addPrize') }}</button>
          <div class="flex items-center gap-3">
            <span class="text-xs" :class="totalLotteryProbability > 100 ? 'text-red-600' : 'text-gray-500 dark:text-gray-400'">{{ t('payment.lottery.totalProbability', { value: totalLotteryProbability.toFixed(2) }) }}</span>
            <button type="button" class="btn btn-primary text-sm" :disabled="lotterySaving" @click="saveLotteryConfig">{{ lotterySaving ? t('common.processing') : t('common.save') }}</button>
          </div>
        </div>
      </section>
      <section v-if="rechargeBonusConfig" class="rounded-lg border border-amber-200 bg-amber-50/50 p-5 shadow-sm dark:border-amber-900/50 dark:bg-dark-800">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h2 class="text-base font-semibold text-amber-800 dark:text-amber-200">{{ t('payment.activities.rechargeTitle') }}</h2>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('payment.activities.rechargeHint') }}</p>
          </div>
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-200">
            <input v-model="rechargeBonusConfig.enabled" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-amber-500 focus:ring-amber-500" />
            {{ t('payment.activities.enabled') }}
          </label>
        </div>
        <RewardTierEditor v-model="rechargeBonusConfig.tiers" />
        <div class="mt-3 flex justify-between gap-3">
          <button type="button" class="btn btn-secondary text-sm" @click="addRewardTier(rechargeBonusConfig)"><Icon name="plus" size="sm" />{{ t('payment.activities.addTier') }}</button>
          <button type="button" class="btn btn-primary text-sm" :disabled="rechargeBonusSaving" @click="saveRechargeBonusConfig">{{ rechargeBonusSaving ? t('common.processing') : t('common.save') }}</button>
        </div>
      </section>
      <section v-if="consumptionRewardConfig" class="rounded-lg border border-emerald-200 bg-emerald-50/50 p-5 shadow-sm dark:border-emerald-900/50 dark:bg-dark-800">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h2 class="text-base font-semibold text-emerald-800 dark:text-emerald-200">{{ t('payment.activities.consumptionTitle') }}</h2>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('payment.activities.consumptionHint') }}</p>
          </div>
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-200">
            <input v-model="consumptionRewardConfig.enabled" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-emerald-600 focus:ring-emerald-600" />
            {{ t('payment.activities.enabled') }}
          </label>
        </div>
        <RewardTierEditor v-model="consumptionRewardConfig.tiers" />
        <div class="mt-3 flex justify-between gap-3">
          <button type="button" class="btn btn-secondary text-sm" @click="addRewardTier(consumptionRewardConfig)"><Icon name="plus" size="sm" />{{ t('payment.activities.addTier') }}</button>
          <button type="button" class="btn btn-primary text-sm" :disabled="consumptionRewardSaving" @click="saveConsumptionRewardConfig">{{ consumptionRewardSaving ? t('common.processing') : t('common.save') }}</button>
        </div>
      </section>
      <!-- Actions -->
      <div class="flex items-center justify-end gap-2">
        <button @click="loadPlans" :disabled="plansLoading" class="btn btn-secondary" :title="t('common.refresh')">
          <Icon name="refresh" size="md" :class="plansLoading ? 'animate-spin' : ''" />
        </button>
        <button @click="openPlanEdit(null)" class="btn btn-primary">{{ t('payment.admin.createPlan') }}</button>
      </div>

      <!-- Plans Table -->
      <DataTable :columns="planColumns" :data="plans" :loading="plansLoading">
        <template #cell-name="{ value, row }">
          <span class="text-sm font-medium" :class="getPlanNameClass(row.group_id)">{{ value }}</span>
        </template>
        <template #cell-group_id="{ value }">
          <span v-if="isGroupMissing(value)" class="text-sm">
            <span class="text-gray-400">#{{ value }}</span>
            <span class="ml-1 badge badge-danger">{{ t('payment.admin.groupMissing') }}</span>
          </span>
          <GroupBadge
            v-else-if="getGroup(value)"
            :name="getGroup(value)!.name"
            :platform="getGroup(value)!.platform"
            :rate-multiplier="getGroup(value)!.rate_multiplier"
          />
          <span v-else class="text-sm text-gray-400">-</span>
        </template>
        <template #cell-price="{ value, row }">
          <div class="text-sm">
            <span class="font-medium text-gray-900 dark:text-white">{{ planCurrencySymbol(row.currency) }}{{ (value ?? 0).toFixed(2) }}</span>
            <span v-if="row.currency" class="ml-1 text-xs text-gray-400">{{ row.currency }}</span>
            <span v-if="row.original_price" class="ml-1 text-xs text-gray-400 line-through">{{ planCurrencySymbol(row.currency) }}{{ row.original_price.toFixed(2) }}</span>
            <div class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              <template v-if="row.balance_price == null">{{ t('payment.admin.defaultBalancePrice') }}</template>
              <template v-else-if="row.balance_price === 0">{{ t('payment.admin.balancePaymentOff') }}</template>
              <template v-else>{{ t('payment.admin.balancePrice') }} ${{ row.balance_price.toFixed(2) }}</template>
            </div>
          </div>
        </template>
        <template #cell-validity_days="{ value, row }">
          <span class="text-sm">{{ value }} {{ t('payment.admin.' + (row.validity_unit || 'days')) }}</span>
        </template>
        <template #cell-for_sale="{ value, row }">
          <button
            type="button"
            :class="[
              'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none focus:ring-2 focus:ring-primary-500 focus:ring-offset-2',
              value ? 'bg-primary-500' : 'bg-gray-300 dark:bg-dark-600'
            ]"
            @click="toggleForSale(row)"
          >
            <span :class="[
              'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
              value ? 'translate-x-4' : 'translate-x-0'
            ]" />
          </button>
        </template>
        <template #cell-actions="{ row }">
          <div class="flex items-center gap-2">
            <button @click="openPlanEdit(row)" class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-blue-50 hover:text-blue-600 dark:hover:bg-blue-900/20 dark:hover:text-blue-400">
              <Icon name="edit" size="sm" />
              <span class="text-xs">{{ t('common.edit') }}</span>
            </button>
            <button @click="confirmDeletePlan(row)" class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-900/20 dark:hover:text-red-400">
              <Icon name="trash" size="sm" />
              <span class="text-xs">{{ t('common.delete') }}</span>
            </button>
          </div>
        </template>
      </DataTable>
    </div>

    <!-- Plan Edit Dialog -->
    <PlanEditDialog :show="showPlanDialog" :plan="editingPlan" :groups="groups" :payment-config="paymentConfig" @close="showPlanDialog = false" @saved="loadPlans" />

    <ConfirmDialog :show="showDeletePlanDialog" :title="t('payment.admin.deletePlan')" :message="t('payment.admin.deletePlanConfirm')" :confirm-text="t('common.delete')" danger @confirm="handleDeletePlan" @cancel="showDeletePlanDialog = false" />
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminPaymentAPI } from '@/api/admin/payment'
import type { AdminPaymentConfig } from '@/api/admin/payment'
import type { RechargeLotteryPrize, RewardTier } from '@/types/payment'
import { extractI18nErrorMessage } from '@/utils/apiError'
import adminAPI from '@/api/admin'
import type { SubscriptionPlan } from '@/types/payment'
import type { AdminGroup } from '@/types'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import RewardTierEditor from '@/components/payment/RewardTierEditor.vue'
import RechargeSubscriptionRewardAdmin from '@/components/payment/RechargeSubscriptionRewardAdmin.vue'
import PlanEditDialog from './PlanEditDialog.vue'
import { currencySymbol } from '@/components/payment/currency'
import { platformTextClass } from '@/utils/platformColors'

const { t } = useI18n()
const appStore = useAppStore()

function planCurrencySymbol(currency?: string): string {
  return currencySymbol(currency || 'USD')
}

// ==================== Groups ====================

const groups = ref<AdminGroup[]>([])
const paymentConfig = ref<AdminPaymentConfig | null>(null)
const lotteryConfig = ref<{ enabled: boolean; threshold: number; prizes: RechargeLotteryPrize[] } | null>(null)
const lotterySaving = ref(false)
const bonusConsumptionRate = ref<number | null>(null)
const bonusConsumptionRateSaving = ref(false)
type RewardConfig = { enabled: boolean; tiers: RewardTier[] }
const rechargeBonusConfig = ref<RewardConfig | null>(null)
const consumptionRewardConfig = ref<RewardConfig | null>(null)
const rechargeBonusSaving = ref(false)
const consumptionRewardSaving = ref(false)
const totalLotteryProbability = computed(() => lotteryConfig.value?.prizes.reduce((total, prize) => total + (Number(prize.probability) || 0), 0) ?? 0)

async function loadGroups() {
  try {
    groups.value = await adminAPI.groups.getAll()
  } catch { /* ignore */ }
}

async function loadPaymentConfig() {
  try {
    const res = await adminPaymentAPI.getConfig()
    paymentConfig.value = res.data
    bonusConsumptionRate.value = res.data.bonus_balance_consumption_rate ?? 1
    lotteryConfig.value = {
      enabled: res.data.recharge_lottery?.enabled ?? false,
      threshold: res.data.recharge_lottery?.threshold ?? 10,
      prizes: (res.data.recharge_lottery?.prizes ?? []).map(prize => ({ ...prize })),
    }
    rechargeBonusConfig.value = { enabled: res.data.recharge_bonus?.enabled ?? false, tiers: (res.data.recharge_bonus?.tiers ?? []).map(tier => ({ ...tier })) }
    consumptionRewardConfig.value = { enabled: res.data.consumption_reward?.enabled ?? false, tiers: (res.data.consumption_reward?.tiers ?? []).map(tier => ({ ...tier })) }
  } catch { /* preview only */ }
}

async function saveBonusConsumptionRate() {
  if (bonusConsumptionRate.value === null || bonusConsumptionRateSaving.value) return
  bonusConsumptionRateSaving.value = true
  try {
    await adminPaymentAPI.updateConfig({ bonus_balance_consumption_rate: Number(bonusConsumptionRate.value) })
    await loadPaymentConfig()
    appStore.showSuccess(t('common.success'))
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    bonusConsumptionRateSaving.value = false
  }
}

function addLotteryPrize() {
  lotteryConfig.value?.prizes.push({ amount: 1, probability: 1 })
}

function removeLotteryPrize(index: number) {
  lotteryConfig.value?.prizes.splice(index, 1)
}

async function saveLotteryConfig() {
  if (!lotteryConfig.value || lotterySaving.value) return
  lotterySaving.value = true
  try {
    await adminPaymentAPI.updateConfig({
      recharge_lottery_enabled: lotteryConfig.value.enabled,
      recharge_lottery_threshold: lotteryConfig.value.threshold,
      recharge_lottery_prizes: lotteryConfig.value.prizes,
    })
    await loadPaymentConfig()
    appStore.showSuccess(t('common.success'))
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    lotterySaving.value = false
  }
}

function addRewardTier(config: RewardConfig) {
  config.tiers.push({ threshold: 10, bonus: 1 })
}

async function saveRechargeBonusConfig() {
  if (!rechargeBonusConfig.value || rechargeBonusSaving.value) return
  rechargeBonusSaving.value = true
  try {
    await adminPaymentAPI.updateConfig({ recharge_bonus_enabled: rechargeBonusConfig.value.enabled, recharge_bonus_tiers: rechargeBonusConfig.value.tiers })
    await loadPaymentConfig()
    appStore.showSuccess(t('common.success'))
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    rechargeBonusSaving.value = false
  }
}

async function saveConsumptionRewardConfig() {
  if (!consumptionRewardConfig.value || consumptionRewardSaving.value) return
  consumptionRewardSaving.value = true
  try {
    await adminPaymentAPI.updateConfig({ consumption_reward_enabled: consumptionRewardConfig.value.enabled, consumption_reward_tiers: consumptionRewardConfig.value.tiers })
    await loadPaymentConfig()
    appStore.showSuccess(t('common.success'))
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    consumptionRewardSaving.value = false
  }
}

function getGroup(id: number): AdminGroup | undefined {
  return groups.value.find(g => g.id === id)
}

function isGroupMissing(id: number): boolean {
  return id > 0 && !groups.value.find(g => g.id === id)
}

function getPlanNameClass(groupId: number): string {
  const group = getGroup(groupId)
  return group ? platformTextClass(group.platform) : 'text-gray-900 dark:text-white'
}


// ==================== Plans ====================

const plansLoading = ref(false)
const plans = ref<SubscriptionPlan[]>([])
const showPlanDialog = ref(false)
const showDeletePlanDialog = ref(false)
const editingPlan = ref<SubscriptionPlan | null>(null)
const deletingPlanId = ref<number | null>(null)

const planColumns = computed((): Column[] => [
  { key: 'id', label: 'ID' },
  { key: 'name', label: t('payment.admin.planName') },
  { key: 'group_id', label: t('payment.admin.group') },
  { key: 'price', label: t('payment.admin.price') },
  { key: 'validity_days', label: t('payment.admin.validity') },
  { key: 'for_sale', label: t('payment.admin.forSale') },
  { key: 'sort_order', label: t('payment.admin.sortOrder') },
  { key: 'actions', label: t('common.actions') },
])

async function loadPlans() {
  plansLoading.value = true
  try {
    const res = await adminPaymentAPI.getPlans()
    // Backend returns features as newline-separated string; parse to array
    plans.value = (res.data || []).map((p: Omit<SubscriptionPlan, 'features'> & { features: string | string[] }) => ({
      ...p,
      features: typeof p.features === 'string'
        ? p.features.split('\n').map((f: string) => f.trim()).filter(Boolean)
        : (p.features || []),
    }))
  }
  catch (err: unknown) { appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))) }
  finally { plansLoading.value = false }
}

function openPlanEdit(plan: SubscriptionPlan | null) {
  editingPlan.value = plan
  showPlanDialog.value = true
}


/** Quick toggle for_sale from the list */
async function toggleForSale(plan: SubscriptionPlan) {
  try {
    await adminPaymentAPI.updatePlan(plan.id, { for_sale: !plan.for_sale })
    plan.for_sale = !plan.for_sale
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  }
}

function confirmDeletePlan(plan: SubscriptionPlan) { deletingPlanId.value = plan.id; showDeletePlanDialog.value = true }
async function handleDeletePlan() {
  if (!deletingPlanId.value) return
  try { await adminPaymentAPI.deletePlan(deletingPlanId.value); appStore.showSuccess(t('common.deleted')); showDeletePlanDialog.value = false; loadPlans() }
  catch (err: unknown) { appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))) }
}

// ==================== Lifecycle ====================

onMounted(() => {
  loadGroups()
  loadPaymentConfig()
  loadPlans()
})
</script>
