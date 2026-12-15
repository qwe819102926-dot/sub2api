<template>
  <BaseDialog :show="true" :title="t(creating ? 'admin.candyPlans.create' : 'admin.candyPlans.edit')"
    width="wide" @close="close">
    <form id="candy-plan-batch-form" class="space-y-4" @submit.prevent="save">
      <p class="text-sm text-gray-600 dark:text-dark-300">
        {{ t(creating ? 'admin.candyPlans.createHint' : 'admin.candyPlans.editHint') }}
      </p>

      <section v-if="creating" class="space-y-2">
        <div class="grid gap-2 sm:grid-cols-2">
          <input v-model.trim="accountQuery" type="search" class="input w-full"
            :placeholder="t('admin.candyPlans.accountSearch')" :aria-label="t('admin.candyPlans.accountSearch')" />
          <select v-model="accountType" class="input w-full" :aria-label="t('admin.candyPlans.account')">
            <option value="apikey">{{ t('admin.candyPlans.apiKeyType') }}</option>
            <option value="upstream">{{ t('admin.candyPlans.upstreamType') }}</option>
          </select>
        </div>
        <div class="max-h-48 overflow-auto rounded-lg border border-gray-200 dark:border-dark-700"
          :aria-busy="accountsLoading">
          <p v-if="accountsLoading || accountsError || !accounts.length" role="status" class="px-3 py-4 text-sm text-gray-500 dark:text-dark-400">
            {{ accountsLoading ? t('common.loading') : accountsError || t('admin.candyPlans.noEligibleAccounts') }}
          </p>
          <template v-else>
            <label v-for="account in accounts" :key="account.id"
              class="flex cursor-pointer items-center gap-2 border-b border-gray-100 px-3 py-2 text-sm last:border-0 dark:border-dark-700">
              <input type="checkbox" class="rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                :checked="picked.has(account.id)" :disabled="busy || (!picked.has(account.id) && picked.size >= 100)"
                :aria-label="t('admin.candyPlans.selectAccount', { name: account.name })"
                @change="pickAccount(account)" />
              <span class="min-w-0 flex-1 truncate">{{ account.name }}</span>
              <span class="text-xs text-gray-500 dark:text-dark-400">{{ account.platform }} · #{{ account.id }}</span>
            </label>
          </template>
        </div>
        <Pagination v-if="accountTotal > accountPageSize" :page="accountPage" :page-size="accountPageSize"
          :total="accountTotal" :show-page-size-selector="false" @update:page="accountPage = $event" />
        <div class="flex items-center justify-between gap-2 text-sm">
          <span role="status">{{ t('admin.candyPlans.selected', { count: picked.size }) }}</span>
          <button v-if="picked.size" type="button" class="text-primary-600 hover:underline dark:text-primary-400"
            :disabled="busy" @click="picked.clear()">{{ t('admin.candyPlans.clearSelection') }}</button>
        </div>
        <p v-if="picked.size >= 100" class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.candyPlans.selectionLimit') }}</p>
        <details v-if="picked.size" class="rounded-lg bg-gray-50 px-3 py-2 text-sm dark:bg-dark-800">
          <summary class="cursor-pointer font-medium">{{ t('admin.candyPlans.selectedAccounts') }}</summary>
          <div class="mt-2 max-h-48 space-y-2 overflow-auto">
            <label v-for="[id, account] in picked" :key="id" class="grid items-center gap-2 sm:grid-cols-2">
              <span class="break-words">{{ account.name }}</span>
              <input v-model.trim="account.model" class="input w-full" maxlength="100" :disabled="busy"
                :placeholder="t('admin.candyPlans.modelOverride')"
                :aria-label="t('admin.candyPlans.modelOverrideFor', { name: account.name })" />
            </label>
          </div>
        </details>
      </section>

      <p v-else class="text-sm font-medium">{{ t('admin.candyPlans.selected', { count: planIds?.length ?? 0 }) }}</p>

      <div class="grid gap-3 sm:grid-cols-2">
        <div v-if="creating" class="space-y-1">
          <label for="candy-common-model" class="input-label">{{ t('admin.candyPlans.commonModel') }}</label>
          <Select id="candy-common-model" :model-value="model" :options="commonModelOptions"
            :aria-label="t('admin.candyPlans.commonModel')" :placeholder="t('admin.candyPlans.chooseModel')"
            :search-placeholder="t('admin.candyPlans.searchModel')" :creatable-prefix="t('admin.candyPlans.useCustomModel')"
            :empty-text="t(modelSourcesFailed ? 'admin.candyPlans.modelLoadFailed' : 'admin.candyPlans.noCommonModels')"
            :disabled="busy || !picked.size" :loading="modelsLoading" searchable creatable clearable
            @update:model-value="model = typeof $event === 'string' ? $event.trim() : ''" />
        </div>
        <label class="block text-sm font-medium">
          <span class="input-label">{{ t('admin.scheduledTests.cronExpression') }}</span>
          <input v-model.trim="cron" class="input mt-1 w-full font-mono" maxlength="100"
            :required="creating" :disabled="busy" placeholder="*/30 * * * *" />
          <span class="mt-1 block text-xs font-normal text-gray-500 dark:text-dark-400">{{ t('admin.scheduledTests.cronHelp') }}</span>
        </label>
        <label class="block text-sm font-medium">
          <span class="input-label">{{ t('admin.scheduledTests.maxResults') }}</span>
          <input v-model="maxResults" type="number" min="1" max="1000" class="input mt-1 w-full"
            :required="creating" :disabled="busy" />
        </label>
        <label class="block text-sm font-medium">
          <span class="input-label">{{ t('common.status') }}</span>
          <select v-model="enabled" class="input mt-1 w-full" :disabled="busy">
            <option v-if="!creating" value="">{{ t('admin.candyPlans.unchanged') }}</option>
            <option value="on">{{ t('admin.candyPlans.enable') }}</option>
            <option value="off">{{ t('admin.candyPlans.pause') }}</option>
          </select>
        </label>
      </div>
      <p v-if="enabled === 'on'" class="rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-900 dark:bg-amber-500/10 dark:text-amber-200">
        {{ t('admin.scheduledTests.manxueCandyHelp') }}
      </p>
      <p v-if="saveError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ saveError }}</p>
    </form>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="close">{{ t('common.cancel') }}</button>
      <button type="submit" form="candy-plan-batch-form" class="btn btn-primary" :disabled="busy || !valid">
        {{ busy ? t('common.loading') : t('common.save') }}
      </button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onScopeDispose, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDebounce } from '@vueuse/core'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import { adminAPI } from '@/api/admin'
import type { CandyPlanSettings } from '@/api/admin/scheduledTests'
import type { AccountListItem } from '@/types'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ planIds?: number[] }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const creating = computed(() => !props.planIds)
const picked = reactive(new Map<number, { name: string; model: string }>())
const accounts = ref<AccountListItem[]>([])
const accountQuery = ref('')
const debouncedQuery = useDebounce(accountQuery, 250)
const accountType = ref('apikey')
const accountPageSize = 15
const accountPage = ref(1)
const accountTotal = ref(0)
const accountsLoading = ref(false)
const accountsError = ref('')
const busy = ref(false)
const saveError = ref('')
const model = ref('')
const cron = ref(creating.value ? '*/30 * * * *' : '')
const maxResults = ref<number | ''>(creating.value ? 100 : '')
const enabled = ref(creating.value ? 'on' : '')
const accountModels = reactive(new Map<number, Set<string>>())
const loadingModelIDs = reactive(new Set<number>())
const modelRequests = new AbortController()
onScopeDispose(() => modelRequests.abort())

const modelsLoading = computed(() => Array.from(picked.keys()).some((id) => loadingModelIDs.has(id)))
const modelSourcesFailed = computed(() =>
  !modelsLoading.value && Array.from(picked.keys()).some((id) => !accountModels.has(id))
)
const commonModelOptions = computed(() => {
  const sources = Array.from(picked.keys(), (id) => accountModels.get(id))
  const first = sources[0]
  if (!first || modelsLoading.value || modelSourcesFailed.value) return []
  return Array.from(first)
    .filter((modelId) => sources.every((source) => source?.has(modelId)))
    .map((modelId) => ({ value: modelId, label: modelId }))
})

const valid = computed(() => {
  if (creating.value) {
    return picked.size > 0 && Array.from(picked.values()).every((account) => account.model || model.value) &&
      model.value.length <= 100 && Boolean(cron.value && maxResults.value)
  }
  return Boolean(cron.value || maxResults.value || enabled.value)
})

watch([debouncedQuery, accountType], () => { accountPage.value = 1 }, { flush: 'sync' })
watch([debouncedQuery, accountType, accountPage], async ([search, type, page], _, cleanup) => {
  if (!creating.value) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  accountsLoading.value = true
  accountsError.value = ''
  try {
    const data = await adminAPI.accounts.list(page, accountPageSize, { search, type, lite: '1' }, { signal: controller.signal })
    if (!controller.signal.aborted) {
      accounts.value = data.items
      accountTotal.value = data.total
    }
  } catch {
    if (!controller.signal.aborted) accountsError.value = t('admin.candyPlans.loadFailed')
  } finally {
    if (!controller.signal.aborted) accountsLoading.value = false
  }
}, { immediate: true })

function pickAccount(account: AccountListItem) {
  if (picked.has(account.id)) {
    picked.delete(account.id)
  } else if (picked.size < 100) {
    picked.set(account.id, { name: account.name, model: '' })
    void loadAccountModels(account.id)
  }
}

async function loadAccountModels(id: number) {
  if (accountModels.has(id) || loadingModelIDs.has(id)) return
  loadingModelIDs.add(id)
  try {
    const entries = await adminAPI.accounts.getAvailableModels(id, modelRequests.signal)
    accountModels.set(id, new Set(entries.map((entry) => entry.id)))
  } catch {
    // The dropdown still accepts a model ID when an account's list is unavailable.
  } finally {
    loadingModelIDs.delete(id)
  }
}

function close() {
  if (!busy.value) emit('close')
}

async function save() {
  if (!valid.value || busy.value) return
  busy.value = true
  saveError.value = ''
  const settings: CandyPlanSettings = {
    cron_expression: cron.value || undefined,
    max_results: maxResults.value || undefined,
    enabled: enabled.value ? enabled.value === 'on' : undefined
  }
  try {
    if (props.planIds) {
      await adminAPI.scheduledTests.updateCandyPlans(settings, props.planIds)
      appStore.showSuccess(t('admin.candyPlans.updated'))
    } else {
      const targets = Array.from(picked, ([id, account]) => ({
        account_id: id,
        model_id: account.model || model.value
      }))
      const result = await adminAPI.scheduledTests.createCandyPlans(settings, targets)
      appStore.showSuccess(t('admin.candyPlans.created', result))
    }
    emit('saved')
  } catch (error) {
    saveError.value = (error as { message?: string })?.message || t('admin.candyPlans.saveFailed')
  } finally {
    busy.value = false
  }
}
</script>
