<template>
  <BaseDialog :show="show" :title="t('subscriptionAction.title')" :show-close-button="!busy" :close-on-escape="!busy" @close="emit('close')">
    <div class="space-y-4">
      <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('subscriptionAction.existing', { name }) }}</p>
      <p v-if="expiresAt" class="text-sm text-gray-500">{{ t('subscriptionAction.expiresAt', { date: formatDateTime(expiresAt) }) }}</p>
      <fieldset :disabled="busy" class="space-y-3">
        <legend class="sr-only">{{ t('subscriptionAction.title') }}</legend>
        <label v-for="action in (['extend', 'reset'] as const)" :key="action" class="flex cursor-pointer items-start gap-3 rounded-xl border p-4" :class="selected === action ? 'border-primary-500 bg-primary-50 dark:bg-primary-900/20' : 'border-gray-200 dark:border-dark-600'">
          <input v-model="selected" type="radio" name="subscription-action" :value="action" class="mt-1" />
          <span>
            <span class="block font-semibold">{{ t(`subscriptionAction.${action === 'extend' ? 'extend' : paid ? 'paidReset' : 'redeemReset'}`) }}</span>
            <span class="mt-1 block text-sm leading-relaxed text-gray-500 dark:text-gray-400">{{ t(`subscriptionAction.${action === 'extend' ? 'extendDescription' : paid ? 'paidResetDescription' : 'redeemResetDescription'}`, { days }) }}</span>
          </span>
        </label>
      </fieldset>
      <p v-if="selected === 'reset'" class="rounded-lg bg-amber-50 p-3 text-sm text-amber-800 dark:bg-amber-950/30 dark:text-amber-200" role="note">{{ t('subscriptionAction.resetWarning') }}</p>
      <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
    </div>
    <template #footer>
      <button class="btn btn-secondary" :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="!selected || busy" data-testid="confirm-subscription-action" @click="selected && emit('confirm', selected)">{{ busy ? t('common.processing') : t(paid ? 'subscriptionAction.continuePayment' : 'subscriptionAction.confirmRedeem') }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ show: boolean; name: string; expiresAt?: string | null; days?: number; paid?: boolean; busy?: boolean; error?: string }>()
const emit = defineEmits<{ close: []; confirm: [action: 'extend' | 'reset'] }>()
const { t } = useI18n()
const selected = ref<'extend' | 'reset' | null>(null)
watch(() => props.show, () => { selected.value = null })
</script>
