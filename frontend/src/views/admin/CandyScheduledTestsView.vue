<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="card overflow-hidden">
        <form class="flex flex-wrap items-center gap-2 border-b border-gray-100 p-4 dark:border-dark-700"
          @submit.prevent="applySearch">
          <input v-model.trim="searchDraft" type="search" class="input w-full sm:w-64"
            :placeholder="t('admin.candyPlans.search')" :aria-label="t('admin.candyPlans.search')" />
          <button type="submit" class="btn btn-secondary">{{ t('admin.candyPlans.applyFilters') }}</button>
          <select v-model="resultFilter" class="input w-auto" :aria-label="t('admin.candyPlans.latestResult')">
            <option value="">{{ t('admin.candyPlans.allResults') }}</option>
            <option v-for="result in resultOptions" :key="result" :value="result">{{ t(resultLabels[result]) }}</option>
          </select>
          <button type="button" class="btn btn-secondary gap-1.5 sm:ml-auto" :disabled="loading" @click="reload++">
            <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
            {{ t('admin.scheduledTests.refreshResults') }}
          </button>
          <button type="button" class="btn btn-primary gap-1.5" @click="batchMode = 'create'">
            <Icon name="plus" size="sm" />
            {{ t('admin.candyPlans.create') }}
          </button>
        </form>

        <div v-if="selected.size" class="flex flex-wrap items-center gap-3 border-b border-primary-100 bg-primary-50 px-4 py-2.5 text-sm dark:border-primary-800 dark:bg-primary-900/20">
          <span role="status" class="font-medium">{{ t('admin.candyPlans.selected', { count: selected.size }) }}</span>
          <button type="button" class="btn btn-secondary" @click="batchMode = 'edit'">{{ t('admin.candyPlans.edit') }}</button>
          <button type="button" class="text-primary-700 hover:underline dark:text-primary-300" @click="selected.clear()">
            {{ t('admin.candyPlans.clearSelection') }}
          </button>
          <span v-if="selected.size >= 100" class="text-xs">{{ t('admin.candyPlans.selectionLimit') }}</span>
        </div>

        <div class="overflow-x-auto" :aria-busy="loading">
          <table class="w-full whitespace-nowrap text-left text-sm">
            <thead class="bg-gray-50 text-xs font-semibold text-gray-600 dark:bg-dark-800 dark:text-dark-300">
              <tr>
                <th scope="col" class="w-10 px-4 py-3">
                  <input type="checkbox" class="rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                    :aria-label="t('admin.candyPlans.selectPage')" :checked="allVisibleSelected"
                    :indeterminate="someVisibleSelected && !allVisibleSelected"
                    :disabled="loading || !items.length" @change="togglePage" />
                </th>
                <th scope="col" class="px-3 py-3">{{ t('admin.candyPlans.account') }}</th>
                <th scope="col" class="px-3 py-3">{{ t('admin.scheduledTests.model') }}</th>
                <th scope="col" class="px-3 py-3">{{ t('admin.candyPlans.latestResult') }}</th>
                <th scope="col" class="px-3 py-3">{{ t('admin.candyPlans.testedAt') }}</th>
                <th scope="col" class="px-3 py-3">{{ t('admin.scheduledTests.schedule') }}</th>
                <th scope="col" class="px-3 py-3">{{ t('admin.scheduledTests.nextRun') }}</th>
                <th scope="col" class="px-4 py-3"><span class="sr-only">{{ t('common.actions') }}</span></th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-if="loading || loadError || !items.length">
                <td colspan="8" class="px-4 py-14 text-center text-gray-500 dark:text-dark-400" role="status">
                  {{ loading ? t('common.loading') : loadError || t(filtered ? 'admin.candyPlans.noMatches' : 'admin.scheduledTests.noPlans') }}
                </td>
              </tr>
              <template v-else>
                <tr v-for="plan in items" :key="plan.id" class="hover:bg-gray-50/70 dark:hover:bg-dark-800/60">
                  <td class="px-4 py-3">
                    <input type="checkbox" class="rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                      :aria-label="t('admin.candyPlans.selectPlan', { name: plan.account_name, model: plan.model_id })"
                      :checked="selected.has(plan.id)" :disabled="!selected.has(plan.id) && selected.size >= 100"
                      @change="togglePlan(plan.id)" />
                  </td>
                  <td class="px-3 py-3">
                    <div class="max-w-44 truncate font-medium" :title="plan.account_name">{{ plan.account_name }}</div>
                    <div class="text-xs text-gray-500 dark:text-dark-400">#{{ plan.account_id }}</div>
                  </td>
                  <td class="px-3 py-3">
                    <div class="max-w-56 truncate font-mono text-xs" :title="plan.model_id">{{ plan.model_id }}</div>
                  </td>
                  <td class="px-3 py-3">
                    <span :class="['inline-flex rounded-full px-2.5 py-1 text-xs font-medium', resultTones[plan.result]]">
                      {{ t(resultLabels[plan.result]) }}
                    </span>
                  </td>
                  <td class="px-3 py-3 text-gray-600 dark:text-dark-300">{{ plan.tested_at ? formatDateTime(plan.tested_at) : '—' }}</td>
                  <td class="px-3 py-3">
                    <div class="font-mono text-xs">{{ plan.cron_expression }}</div>
                    <div class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                      {{ t(plan.enabled ? 'admin.scheduledTests.enabled' : 'admin.candyPlans.paused') }}
                    </div>
                  </td>
                  <td class="px-3 py-3 text-gray-600 dark:text-dark-300">{{ plan.enabled && plan.next_run_at ? formatDateTime(plan.next_run_at) : '—' }}</td>
                  <td class="px-4 py-3 text-right">
                    <div class="flex items-center justify-end gap-3">
                      <button type="button" class="btn btn-secondary px-2.5 py-1 text-xs"
                        :disabled="plan.result === 'running' || starting.has(plan.id)"
                        @click="runPlan = plan">
                        {{ t(starting.has(plan.id) ? 'admin.candyPlans.startingRun' : 'admin.candyPlans.runNow') }}
                      </button>
                      <button type="button" class="font-medium text-primary-700 hover:underline dark:text-primary-300" @click="historyPlan = plan">
                        {{ t('admin.candyPlans.history') }}
                      </button>
                    </div>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
        <div v-if="total > pageSize" class="border-t border-gray-100 px-4 py-2 dark:border-dark-700">
          <Pagination :page="page" :page-size="pageSize" :total="total" :show-page-size-selector="false"
            @update:page="page = $event" />
        </div>
      </div>
    </div>

    <CandyPlanBatchDialog v-if="batchMode" :plan-ids="batchMode === 'edit' ? Array.from(selected) : undefined"
      @close="batchMode = null" @saved="batchSaved" />
    <ConfirmDialog v-if="runPlan" :show="true" :title="t('admin.candyPlans.runNow')"
      :message="t('admin.candyPlans.runConfirmation', { account: runPlan.account_name, model: runPlan.model_id })"
      :confirm-text="t('admin.candyPlans.runNow')" @confirm="startRun" @cancel="runPlan = null" />
    <BaseDialog v-if="historyPlan" :show="true" :title="t('admin.candyPlans.historyTitle', { name: historyPlan.account_name })"
      width="wide" @close="historyPlan = null">
      <p class="mb-3 font-mono text-sm text-gray-500 dark:text-dark-400">{{ historyPlan.model_id }}</p>
      <p v-if="historyLoading || historyError || !history.length" role="status" class="py-6 text-center text-sm text-gray-500 dark:text-dark-400">
        {{ historyLoading ? t('common.loading') : historyError || t('admin.scheduledTests.noResults') }}
      </p>
      <div v-else class="space-y-2">
        <div v-for="entry in history" :key="entry.id" class="rounded-lg border border-gray-200 p-3 dark:border-dark-700">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span :class="['rounded-full px-2.5 py-1 text-xs font-medium', resultTones[historyStatus(entry)]]">
              {{ t(resultLabels[historyStatus(entry)]) }}
            </span>
            <span class="text-xs text-gray-500 dark:text-dark-400">{{ formatDateTime(entry.started_at) }}</span>
          </div>
          <pre v-if="entry.error_message || entry.response_text"
            class="mt-2 max-h-32 overflow-auto whitespace-pre-wrap break-words rounded bg-gray-50 p-2 text-xs dark:bg-dark-800">{{ entry.error_message || entry.response_text }}</pre>
        </div>
      </div>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useIntervalFn } from '@vueuse/core'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import CandyPlanBatchDialog from '@/components/admin/account/CandyPlanBatchDialog.vue'
import { Icon } from '@/components/icons'
import { adminAPI } from '@/api/admin'
import type { CandyPlanResult, CandyPlanSummary } from '@/api/admin/scheduledTests'
import type { ScheduledTestResult } from '@/types'
import { formatDateTime } from '@/utils/format'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const appStore = useAppStore()
const page = ref(1)
const pageSize = 25
const total = ref(0)
const items = ref<CandyPlanSummary[]>([])
const searchDraft = ref('')
const search = ref('')
const resultFilter = ref('')
const filtered = computed(() => Boolean(search.value || resultFilter.value))
const reload = ref(0)
const liveReload = ref(0)
let listRequest: AbortController | undefined
const loading = ref(false)
const loadError = ref('')
const selected = reactive(new Set<number>())
const allVisibleSelected = computed(() => items.value.length > 0 && items.value.every((plan) => selected.has(plan.id)))
const someVisibleSelected = computed(() => items.value.some((plan) => selected.has(plan.id)))
const batchMode = ref<'create' | 'edit' | null>(null)
const runPlan = ref<CandyPlanSummary | null>(null)
const starting = reactive(new Set<number>())
const historyPlan = ref<CandyPlanSummary | null>(null)
const history = ref<ScheduledTestResult[]>([])
const historyLoading = ref(false)
const historyError = ref('')
const resultOptions: CandyPlanResult[] = ['correct', 'incorrect', 'failed', 'running', 'not_run']
const resultLabels: Record<CandyPlanResult, string> = {
  correct: 'admin.scheduledTests.correct',
  incorrect: 'admin.scheduledTests.incorrect',
  failed: 'admin.scheduledTests.requestFailed',
  running: 'admin.scheduledTests.running',
  not_run: 'admin.candyPlans.notRun'
}
const resultTones: Record<CandyPlanResult, string> = {
  correct: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-500/15 dark:text-emerald-300',
  incorrect: 'bg-rose-100 text-rose-800 dark:bg-rose-500/15 dark:text-rose-300',
  failed: 'bg-amber-100 text-amber-900 dark:bg-amber-500/15 dark:text-amber-300',
  running: 'bg-blue-100 text-blue-800 dark:bg-blue-500/15 dark:text-blue-300',
  not_run: 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-dark-200'
}

watch([search, resultFilter], () => { page.value = 1 }, { flush: 'sync' })
watch([page, search, resultFilter, reload, liveReload], async ([currentPage, query, result, revision, tick], previous, cleanup) => {
  const controller = new AbortController()
  listRequest = controller
  cleanup(() => controller.abort())
  const background = previous[0] === currentPage && previous[1] === query && previous[2] === result &&
    previous[3] === revision && previous[4] !== tick
  if (!background) {
    loading.value = true
    loadError.value = ''
  }
  try {
    const data = await adminAPI.scheduledTests.listCandyPlans(
      { page: currentPage, page_size: pageSize, search: query, result }, controller.signal
    )
    if (controller.signal.aborted) return
    items.value = data.items
    total.value = data.total
    if (currentPage > data.pages) page.value = data.pages
  } catch {
    if (!controller.signal.aborted && !background) {
      items.value = []
      total.value = 0
      loadError.value = t('admin.candyPlans.loadFailed')
    }
  } finally {
    if (listRequest === controller) listRequest = undefined
    if (!controller.signal.aborted) loading.value = false
  }
}, { immediate: true })

useIntervalFn(() => {
  if (!historyPlan.value && !listRequest && items.value.some((plan) => plan.result === 'running')) liveReload.value++
}, 10000)

watch(historyPlan, (plan, _, cleanup) => {
  if (!plan) return
  const controller = new AbortController()
  let timer: ReturnType<typeof setTimeout> | undefined
  cleanup(() => {
    controller.abort()
    clearTimeout(timer)
  })
  history.value = []
  historyError.value = ''
  historyLoading.value = true

  async function loadHistory(planID: number) {
    const wasRunning = history.value.some((entry) => entry.status === 'running')
    try {
      const results = await adminAPI.scheduledTests.listResults(planID, 50, controller.signal)
      if (controller.signal.aborted) return
      history.value = results.filter((entry) => entry.provider === 'manxue')
      historyError.value = ''
      if (history.value.some((entry) => entry.status === 'running')) {
        timer = setTimeout(() => { void loadHistory(planID) }, 5000)
      } else if (wasRunning) {
        liveReload.value++
      }
    } catch {
      if (controller.signal.aborted) return
      if (wasRunning) {
        timer = setTimeout(() => { void loadHistory(planID) }, 10000)
      } else {
        historyError.value = t('admin.candyPlans.historyLoadFailed')
      }
    } finally {
      if (!controller.signal.aborted) historyLoading.value = false
    }
  }
  void loadHistory(plan.id)
})

function historyStatus(entry: ScheduledTestResult): CandyPlanResult {
  return entry.status === 'running' || entry.status === 'correct' || entry.status === 'incorrect' ? entry.status : 'failed'
}

async function startRun() {
  const plan = runPlan.value
  runPlan.value = null
  if (!plan || starting.has(plan.id)) return
  starting.add(plan.id)
  try {
    await adminAPI.scheduledTests.runCandyPlan(plan.id)
    historyPlan.value = plan
  } catch (error) {
    if ((error as { reason?: string })?.reason === 'CANDY_RUN_CONFLICT') {
      appStore.showError(t('admin.candyPlans.runConflict'))
    } else {
      appStore.showError(t('admin.candyPlans.runFailed'))
    }
  } finally {
    starting.delete(plan.id)
    liveReload.value++
  }
}

function applySearch() {
  search.value = searchDraft.value
  page.value = 1
  reload.value++
}

function togglePlan(id: number) {
  if (selected.has(id)) selected.delete(id)
  else if (selected.size < 100) selected.add(id)
}

function togglePage() {
  if (allVisibleSelected.value) {
    for (const plan of items.value) selected.delete(plan.id)
    return
  }
  for (const plan of items.value) {
    if (selected.size >= 100) break
    selected.add(plan.id)
  }
}

function batchSaved() {
  batchMode.value = null
  selected.clear()
  reload.value++
}
</script>
