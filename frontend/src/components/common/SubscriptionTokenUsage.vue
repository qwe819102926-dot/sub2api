<template>
  <div v-for="row in rows" :key="row.key" class="space-y-1.5" data-testid="subscription-token-usage">
    <div class="flex flex-wrap justify-between gap-x-3 gap-y-1 text-xs text-gray-600 dark:text-gray-300">
      <span>{{ t(`admin.groups.subscription.${row.key}TokenLimit`) }}</span>
      <span>{{ row.used.toLocaleString() }} / {{ row.limit.toLocaleString() }} tokens</span>
    </div>
    <div class="h-1.5 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
      <div
        class="h-full rounded-full"
        :class="row.percentage >= 90 ? 'bg-red-500' : 'bg-primary-500'"
        :style="{ width: `${row.percentage}%` }"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UserSubscription } from '@/types'
import { subscriptionTokenUsageRows } from '@/utils/subscriptionTokenQuota'

const props = defineProps<{ subscription: UserSubscription }>()
const { t } = useI18n()
const rows = computed(() => subscriptionTokenUsageRows(props.subscription))
</script>
