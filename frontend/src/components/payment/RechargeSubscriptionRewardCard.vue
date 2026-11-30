<template>
  <div v-if="items.length || error" class="space-y-4">
    <p v-if="error" role="alert" class="rounded-xl border border-red-200 p-4 text-sm text-red-600">{{ error }} <button type="button" class="underline" @click="load">{{ t('rechargeSubscription.retry') }}</button></p>
    <section v-for="status in items" :key="status.campaign.id" class="rounded-xl border border-sky-200 bg-white p-5 shadow-sm dark:border-sky-900/50 dark:bg-dark-800" aria-live="polite">
      <div class="flex flex-wrap items-start justify-between gap-4">
        <div><div class="flex items-center gap-2"><Icon name="gift" size="md" class="text-sky-500" /><h2 class="font-semibold">{{ status.campaign.title }}</h2></div><p class="mt-1 text-xs text-gray-500">{{ t('rechargeSubscription.period', { start: status.campaign.start_date, end: status.campaign.end_date }) }}</p></div>
        <span v-if="status.granted" data-testid="reward-granted" class="rounded-full bg-emerald-50 px-3 py-1 text-sm text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-200">{{ t('rechargeSubscription.granted') }}</span>
        <span v-else-if="!status.campaign.enabled" class="text-sm text-gray-500">{{ t('rechargeSubscription.paused') }}</span>
        <span v-else-if="status.campaign.start_date > today" class="text-sm text-gray-500">{{ t('rechargeSubscription.upcoming') }}</span>
        <span v-else-if="status.total_recharged >= status.campaign.threshold" class="text-sm text-sky-600">{{ t('rechargeSubscription.pending') }}</span>
        <router-link v-else class="btn btn-primary" to="/purchase?tab=recharge">{{ t('rechargeSubscription.recharge') }}</router-link>
      </div>
      <div class="mt-5 flex flex-wrap items-baseline gap-2"><strong class="text-2xl tabular-nums">{{ amount(status.total_recharged, status.campaign.currency) }}</strong><span class="text-sm text-gray-500">/ {{ amount(status.campaign.threshold, status.campaign.currency) }}</span></div>
      <div role="progressbar" :aria-label="t('rechargeSubscription.progress')" :aria-valuenow="progress(status)" aria-valuemin="0" aria-valuemax="100" class="mt-2 h-2 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700"><div class="h-full rounded-full bg-sky-500 transition-all" :style="{ width: `${progress(status)}%` }" /></div>
      <p v-if="!status.granted && status.total_recharged < status.campaign.threshold" class="mt-2 text-xs text-gray-500">{{ t('rechargeSubscription.remaining', { amount: amount(Math.max(0, status.campaign.threshold - status.total_recharged), status.campaign.currency) }) }}</p>
      <p class="mt-4 text-sm font-medium">{{ t('rechargeSubscription.reward', { name: status.reward_group?.name || `#${status.campaign.reward_group_id}`, days: status.campaign.reward_days }) }}</p>
      <p v-if="quotaDescription(status)" class="mt-1 text-xs text-gray-500">{{ quotaDescription(status) }}</p>
      <p class="mt-2 text-xs leading-5 text-gray-500">{{ t('rechargeSubscription.rules', { currency: status.campaign.currency }) }}</p>
      <div class="mt-3 flex flex-wrap items-center justify-between gap-3">
        <router-link v-if="status.granted" to="/subscriptions" class="text-sm text-sky-600 underline">{{ t('rechargeSubscription.viewSubscription') }}</router-link>
        <span v-if="status.granted_at" class="text-xs text-gray-500">{{ t('rechargeSubscription.grantedAt', { time: new Date(status.granted_at).toLocaleString(undefined, { timeZone: 'Asia/Shanghai' }) }) }}</span>
        <button type="button" class="text-xs text-gray-500 underline" :disabled="loading" @click="load">{{ t('common.refresh') }}</button>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { rechargeSubscriptionRewardsAPI as api, type RechargeSubscriptionStatus } from '@/api/rechargeSubscriptionRewards'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { extractI18nErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const subscriptions = useSubscriptionStore()
const items = ref<RechargeSubscriptionStatus[]>([])
const loading = ref(false)
const error = ref('')
const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date())
function progress(status: RechargeSubscriptionStatus) { return Math.min(100, Math.max(0, status.total_recharged / status.campaign.threshold * 100)) }
function quotaDescription(status: RechargeSubscriptionStatus) {
  const group = status.reward_group
  if (!group) return ''
  return (['daily', 'weekly', 'monthly'] as const).flatMap(window => {
    const money = group[`${window}_limit_usd`]
    const tokens = group[`${window}_token_limit`]
    return [money ? t(`rechargeSubscription.${window}Money`, { amount: money }) : '', tokens ? t(`rechargeSubscription.${window}Tokens`, { amount: tokens.toLocaleString() }) : ''].filter(Boolean)
  }).join(' · ')
}
function amount(value: number, currency: string) { return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(value) }
async function load() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try { const { data } = await api.status(); if (data.items.some(item => item.granted && !items.value.some(previous => previous.campaign.id === item.campaign.id && previous.granted))) subscriptions.invalidateCache(); items.value = data.items } catch (err) { error.value = extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')) } finally { loading.value = false }
}
onMounted(load)
</script>
