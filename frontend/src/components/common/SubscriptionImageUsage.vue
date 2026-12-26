<template>
  <div class="space-y-2 rounded-xl bg-primary-50 p-4 dark:bg-primary-900/20" data-testid="subscription-image-usage">
    <div class="flex flex-wrap items-center justify-between gap-2 text-sm">
      <span class="font-semibold text-gray-900 dark:text-white">{{ t('imageSubscription.title') }}</span>
      <span class="text-gray-500 dark:text-gray-400">{{ t('imageSubscription.total', { count: total.toLocaleString() }) }}</span>
    </div>
    <div class="flex flex-wrap justify-between gap-2 text-sm">
      <span class="text-gray-600 dark:text-gray-300">{{ t('imageSubscription.used', { count: used.toLocaleString() }) }}</span>
      <span class="font-semibold" :class="remaining > 0 ? 'text-primary-700 dark:text-primary-300' : 'text-red-600 dark:text-red-400'">{{ t('imageSubscription.remaining', { count: remaining.toLocaleString() }) }}</span>
    </div>
    <div role="progressbar" :aria-label="t('imageSubscription.title')" :aria-valuenow="Math.min(used, total)" :aria-valuemax="total" :aria-valuemin="0" class="h-2 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
      <div class="h-full rounded-full" :class="remaining > 0 ? 'bg-primary-500' : 'bg-red-500'" :style="{ width: `${Math.min(100, total ? used / total * 100 : 0)}%` }" />
    </div>
    <p class="text-xs text-gray-500 dark:text-gray-400">{{ t(remaining > 0 ? 'imageSubscription.validityHint' : 'imageSubscription.exhausted') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UserSubscription } from '@/types'

const props = defineProps<{ subscription: UserSubscription }>()
const { t } = useI18n()
const total = computed(() => props.subscription.image_limit ?? 0)
const used = computed(() => props.subscription.image_usage ?? 0)
const remaining = computed(() => Math.max(0, total.value - used.value))
</script>
