<template>
  <div class="overflow-hidden rounded-b-2xl">
    <div class="flex flex-wrap items-center gap-3 border-b border-gray-100 px-4 py-3 dark:border-dark-700 sm:px-6">
      <div role="group" :aria-label="t('usage.upstreamUsage.title')" class="inline-flex gap-1">
        <button
          v-for="option in views"
          :key="option.key"
          type="button"
          class="btn px-3 py-1.5 text-sm"
          :class="view === option.key ? 'btn-primary' : 'btn-secondary'"
          :aria-pressed="view === option.key"
          @click="setView(option.key)"
        >
          {{ t(option.label) }}
        </button>
      </div>
      <button v-if="selectedURL !== null" type="button" class="btn btn-secondary px-3 py-1.5 text-sm" @click="setView('account')">
        {{ t('usage.upstreamUsage.allAccounts') }}
      </button>
      <p class="basis-full text-xs text-gray-500 dark:text-gray-400">{{ t('usage.upstreamUsage.scope') }}</p>
    </div>

    <div v-if="loading" class="py-12 text-center" role="status"><LoadingSpinner /></div>
    <p v-else-if="failed" class="py-12 text-center text-sm text-red-600 dark:text-red-400" role="alert">
      {{ t('usage.upstreamUsage.loadFailed') }}
    </p>
    <p v-else-if="rows.length === 0" class="py-12 text-center text-sm text-gray-500">
      {{ t('admin.dashboard.noDataAvailable') }}
    </p>
    <template v-else>
      <div class="overflow-x-auto">
        <table class="w-full table-auto divide-y divide-gray-200 text-sm dark:divide-dark-700">
          <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-800 dark:text-gray-400">
            <tr>
              <th v-if="view === 'account'" scope="col" class="px-4 py-3 text-left">{{ t('usage.upstreamUsage.account') }}</th>
              <th scope="col" class="px-4 py-3 text-left">Base URL</th>
              <th v-if="view === 'url'" scope="col" class="whitespace-nowrap px-4 py-3 text-right">{{ t('usage.upstreamUsage.accounts') }}</th>
              <th scope="col" class="whitespace-nowrap px-4 py-3 text-right">{{ t('usage.upstreamUsage.requests') }}</th>
              <th scope="col" class="whitespace-nowrap px-4 py-3 text-right">{{ t('usage.upstreamUsage.tokens') }}</th>
              <th scope="col" class="whitespace-nowrap px-4 py-3 text-right">{{ t('usage.upstreamUsage.cost') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="row in visibleRows" :key="row.key">
              <td v-if="view === 'account'" class="px-4 py-3 font-medium">
                {{ row.name }} <span class="whitespace-nowrap text-gray-500">#{{ row.key }}</span>
              </td>
              <td class="min-w-48 break-all px-4 py-3">
                <button
                  v-if="view === 'url'"
                  type="button"
                  class="text-left text-primary-600 hover:underline dark:text-primary-400"
                  :title="t('usage.upstreamUsage.openAccounts')"
                  @click="setView('account', row.base_url)"
                >
                  {{ row.base_url || t('usage.upstreamUsage.unknownURL') }}
                </button>
                <span v-else>{{ row.base_url || t('usage.upstreamUsage.unknownURL') }}</span>
              </td>
              <td v-if="view === 'url'" class="whitespace-nowrap px-4 py-3 text-right tabular-nums">{{ row.accountCount.toLocaleString() }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right tabular-nums">{{ row.requests.toLocaleString() }}</td>
              <td
                class="whitespace-nowrap px-4 py-3 text-right tabular-nums"
                :title="row.total_tokens.toLocaleString()"
              >{{ formatCompactNumber(row.total_tokens) }}</td>
              <td class="whitespace-nowrap px-4 py-3 text-right tabular-nums">${{ formatCostFixed(row.account_cost, 4) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <Pagination
        v-model:page="page"
        :total="rows.length"
        :page-size="pageSize"
        @update:page-size="updatePageSize"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getUpstreamAccounts, type AdminUsageQueryParams, type UpstreamAccountUsage } from '@/api/admin/usage'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Pagination from '@/components/common/Pagination.vue'
import { formatCompactNumber, formatCostFixed } from '@/utils/format'

const props = defineProps<{ params: AdminUsageQueryParams }>()
const { t } = useI18n()

const views = [
  { key: 'account', label: 'usage.upstreamUsage.byAccount' },
  { key: 'url', label: 'usage.upstreamUsage.byURL' },
] as const
type View = (typeof views)[number]['key']
type UsageRow = Pick<UpstreamAccountUsage, 'base_url' | 'requests' | 'total_tokens' | 'account_cost'> & {
  key: string | number
  name: string
  accountCount: number
}

const view = ref<View>('account')
const selectedURL = ref<string | null>(null)
const page = ref(1)
const pageSize = ref(20)
const accounts = ref<UpstreamAccountUsage[]>([])
const loading = ref(false)
const failed = ref(false)
let request: AbortController | undefined

const rows = computed<UsageRow[]>(() => {
  if (view.value === 'account') {
    return accounts.value
      .filter(account => selectedURL.value === null || account.base_url === selectedURL.value)
      .map(account => ({ ...account, key: account.account_id, name: account.account_name, accountCount: 1 }))
  }

  const grouped = new Map<string, UsageRow>()
  for (const { base_url, requests, total_tokens, account_cost } of accounts.value) {
    const group = grouped.get(base_url)
    if (group) {
      group.accountCount++
      group.requests += requests
      group.total_tokens += total_tokens
      group.account_cost += account_cost
    } else {
      grouped.set(base_url, { base_url, requests, total_tokens, account_cost, key: base_url, name: '', accountCount: 1 })
    }
  }
  return [...grouped.values()].sort((a, b) => b.requests - a.requests || a.base_url.localeCompare(b.base_url))
})

const visibleRows = computed(() => rows.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value))

function setView(next: View, baseURL: string | null = null) {
  view.value = next
  selectedURL.value = baseURL
  page.value = 1
}

function updatePageSize(size: number) {
  pageSize.value = size
  page.value = 1
}

async function reload() {
  request?.abort()
  const controller = new AbortController()
  request = controller
  loading.value = true
  failed.value = false
  try {
    const result = await getUpstreamAccounts(props.params, controller.signal)
    if (!controller.signal.aborted) {
      accounts.value = result
      page.value = 1
    }
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

watch(() => props.params, () => {
  selectedURL.value = null
  void reload()
}, { immediate: true })
onUnmounted(() => request?.abort())
defineExpose({ reload })
</script>
