<template>
  <section class="rounded-xl border border-sky-200 bg-white p-5 shadow-sm dark:border-sky-900/50 dark:bg-dark-800">
    <h2 class="text-base font-semibold text-sky-800 dark:text-sky-200">{{ t('rechargeSubscription.adminTitle') }}</h2>
    <p class="mt-1 text-xs leading-5 text-gray-500">{{ t('rechargeSubscription.adminHint') }}</p>
    <div class="mt-4 flex flex-wrap items-end gap-3"><label class="min-w-0 flex-1 text-sm">{{ t('rechargeSubscription.selectCampaign') }}<select :value="config.id" class="input mt-1" @change="selectCampaign(Number(($event.target as HTMLSelectElement).value))"><option :value="0">{{ t('rechargeSubscription.newCampaign') }}</option><option v-for="campaign in campaigns" :key="campaign.id" :value="campaign.id">#{{ campaign.id }} {{ campaign.title }} ({{ campaign.start_date }} ~ {{ campaign.end_date }})</option></select></label><button type="button" class="btn btn-secondary" @click="selectCampaign(0)">{{ t('rechargeSubscription.newCampaign') }}</button></div>
    <p v-if="error" role="alert" class="mt-3 text-sm text-red-600">{{ error }} <button type="button" class="underline" @click="load">{{ t('rechargeSubscription.retry') }}</button></p>
    <form class="mt-4 space-y-4" @submit.prevent="save">
      <label class="flex items-center gap-2 text-sm"><input v-model="config.enabled" type="checkbox" />{{ t('rechargeSubscription.enabled') }}</label>
      <p v-if="frozen" class="rounded-lg bg-amber-50 p-3 text-xs text-amber-800 dark:bg-amber-900/20 dark:text-amber-200">{{ t('rechargeSubscription.frozen') }}</p>
      <fieldset :disabled="frozen" class="grid gap-4 md:grid-cols-3">
        <label class="text-sm">{{ t('rechargeSubscription.titleLabel') }}<input v-model="config.title" class="input mt-1" maxlength="100" required /></label>
        <label class="text-sm">{{ t('rechargeSubscription.startDate') }}<input v-model="config.start_date" type="date" class="input mt-1" required /></label>
        <label class="text-sm">{{ t('rechargeSubscription.endDate') }}<input v-model="config.end_date" type="date" :min="config.start_date" class="input mt-1" required /></label>
        <label class="text-sm">{{ t('rechargeSubscription.threshold') }}<input v-model.number="config.threshold" type="number" min="0.001" max="1000000000" step="any" class="input mt-1" required /></label>
        <label class="text-sm">{{ t('rechargeSubscription.currency') }}<input v-model="config.currency" maxlength="3" minlength="3" placeholder="CNY" class="input mt-1 uppercase" required /></label>
        <label class="text-sm">{{ t('rechargeSubscription.rewardDays') }}<input v-model.number="config.reward_days" type="number" min="1" max="36500" class="input mt-1" required /></label>
        <label class="text-sm md:col-span-2">{{ t('rechargeSubscription.rewardGroup') }}<select v-model.number="config.reward_group_id" class="input mt-1" :required="config.enabled"><option :value="0">{{ t('rechargeSubscription.selectGroup') }}</option><option v-for="group in rewardGroups" :key="group.id" :value="group.id">{{ group.name }}</option></select></label>
      </fieldset>
      <p class="text-xs leading-5 text-gray-500">{{ t('rechargeSubscription.groupHint') }} <router-link to="/admin/groups" class="text-sky-600 underline">{{ t('rechargeSubscription.manageGroups') }}</router-link></p>
      <div v-if="selectedGroup" class="rounded-lg bg-sky-50 p-3 text-xs leading-6 dark:bg-sky-900/20"><p>{{ selectedGroup.name }}</p><p v-for="window in windows" :key="window">{{ t(`rechargeSubscription.${window}Label`) }}: {{ selectedGroup[`${window}_limit_usd`] || '—' }} {{ t('rechargeSubscription.quotaUnits') }} / {{ selectedGroup[`${window}_token_limit`]?.toLocaleString() || '—' }} Tokens</p></div>
      <div class="flex justify-end"><button type="submit" class="btn btn-primary" :disabled="saving">{{ saving ? t('common.processing') : t('common.save') }}</button></div>
    </form>
    <div v-if="config.id" class="mt-5 border-t border-gray-100 pt-4 dark:border-dark-700">
      <div class="flex items-center justify-between gap-3"><h3 class="text-sm font-medium">{{ t('rechargeSubscription.report') }}</h3><button type="button" class="btn btn-secondary" :disabled="reportLoading" @click="loadReport(1)">{{ t('common.refresh') }}</button></div>
      <p v-if="reportError" class="mt-2 text-sm text-red-600" role="alert">{{ reportError }}</p>
      <template v-if="report">
        <p class="mt-3 text-sm">{{ t('rechargeSubscription.reportSummary', { total: report.total, eligible: report.eligible_users, granted: report.granted_users }) }}</p>
        <div class="mt-3 overflow-x-auto"><table class="w-full text-left text-xs"><thead><tr class="text-gray-500"><th class="p-2">{{ t('rechargeSubscription.user') }}</th><th class="p-2">{{ t('rechargeSubscription.rechargeAmount') }}</th><th class="p-2">{{ t('rechargeSubscription.grantTime') }}</th><th class="p-2">{{ t('rechargeSubscription.subscriptionId') }}</th></tr></thead><tbody><tr v-for="row in report.items" :key="row.user_id" class="border-t border-gray-100 dark:border-dark-700"><td class="p-2">#{{ row.user_id }} {{ row.email }}</td><td class="p-2 tabular-nums">{{ row.total_recharged.toFixed(3) }} {{ report.campaign.currency }}</td><td class="p-2 whitespace-nowrap">{{ row.granted_at ? new Date(row.granted_at).toLocaleString(undefined, { timeZone: 'Asia/Shanghai' }) : t('rechargeSubscription.notGranted') }}</td><td class="p-2">{{ row.subscription_id || '—' }}</td></tr></tbody></table></div>
        <p v-if="!report.items.length" class="mt-3 text-sm text-gray-500">{{ t('rechargeSubscription.empty') }}</p>
        <div v-if="report.total > 20" class="mt-3 flex items-center justify-end gap-3"><button type="button" class="btn btn-secondary" :disabled="report.page === 1 || reportLoading" @click="loadReport(report.page - 1)">‹</button><span class="text-xs">{{ report.page }} / {{ Math.ceil(report.total / 20) }}</span><button type="button" class="btn btn-secondary" :disabled="report.page * 20 >= report.total || reportLoading" @click="loadReport(report.page + 1)">›</button></div>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AdminGroup } from '@/types'
import type { SubscriptionPlan } from '@/types/payment'
import { rechargeSubscriptionRewardsAPI as api, type RechargeSubscriptionCampaign, type RechargeSubscriptionReport } from '@/api/rechargeSubscriptionRewards'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ groups: AdminGroup[]; plans: SubscriptionPlan[] }>()
const { t } = useI18n()
const appStore = useAppStore()
const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date())
function newCampaign(): RechargeSubscriptionCampaign { return { id: 0, title: t('rechargeSubscription.adminTitle'), enabled: false, start_date: today, end_date: today, threshold: 10, currency: 'CNY', reward_group_id: 0, reward_days: 30 } }
const config = ref<RechargeSubscriptionCampaign>(newCampaign())
const campaigns = ref<RechargeSubscriptionCampaign[]>([])
const error = ref('')
const saving = ref(false)
const report = ref<RechargeSubscriptionReport | null>(null)
const reportError = ref('')
const reportLoading = ref(false)
const windows = ['daily', 'weekly', 'monthly'] as const
const frozen = computed(() => !!config.value.rules_locked)
const rewardGroups = computed(() => props.groups.filter(group => group.subscription_type === 'subscription' && group.status === 'active' && !props.plans.some(plan => plan.group_id === group.id)))
const selectedGroup = computed(() => props.groups.find(group => group.id === config.value.reward_group_id))
function message(err: unknown) { return extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')) }
function selectCampaign(id: number) { config.value = { ...(campaigns.value.find(campaign => campaign.id === id) || newCampaign()) }; report.value = null; reportError.value = ''; reportLoading.value = false; if (id) void loadReport(1) }
async function load() {
  error.value = ''
  try { campaigns.value = (await api.list()).data.items; if (!config.value.id && campaigns.value.length) selectCampaign(campaigns.value[0].id) } catch (err) { error.value = message(err) }
}
async function save() {
  if (saving.value) return
  saving.value = true
  try { config.value = (await api.save(config.value)).data; await load(); await loadReport(1); appStore.showSuccess(t('common.success')) } catch (err) { appStore.showError(message(err)) } finally { saving.value = false }
}
async function loadReport(page: number) {
  if (!config.value.id) return
  const id = config.value.id
  reportLoading.value = true
  reportError.value = ''
  try { const { data } = await api.report(id, page); if (config.value.id === id) report.value = data } catch (err) { if (config.value.id === id) reportError.value = message(err) } finally { if (config.value.id === id) reportLoading.value = false }
}
onMounted(load)
</script>
