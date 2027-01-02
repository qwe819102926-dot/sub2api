<template>
  <BaseDialog :show="show" :title="`分组检测 · ${group?.name || ''}`" width="wide" @close="$emit('close')">
    <div v-if="loading" class="py-8 text-center text-sm text-gray-500">加载检测配置…</div>
    <div v-else class="space-y-4">
      <div class="rounded-lg border border-blue-100 bg-blue-50/60 p-3 text-xs text-blue-800 dark:border-blue-900/50 dark:bg-blue-950/20 dark:text-blue-200">
        每次结果都会记录实际命中的账号，指纹检测按 SDK 规则发送 3 个请求。
      </div>
      <section v-for="probe in probes" :key="probe.probe_type" class="rounded-xl border border-gray-200 p-4 dark:border-dark-600">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h3 class="font-medium text-gray-900 dark:text-white">{{ probe.probe_type === 'candy' ? '糖果测试' : '指纹测试' }}</h3>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ probe.last_summary || '尚未运行' }}</p>
          </div>
          <div class="flex items-center gap-2">
            <button class="btn btn-secondary text-xs" :disabled="busy === probe.probe_type" @click="run(probe.probe_type)">{{ busy === probe.probe_type ? '测试中…' : '立即测试' }}</button>
            <button class="relative inline-flex h-6 w-11 items-center rounded-full transition-colors" :class="probe.enabled ? 'bg-primary-500' : 'bg-gray-300 dark:bg-dark-600'" @click="toggle(probe)">
              <span class="inline-block h-4 w-4 transform rounded-full bg-white shadow transition-transform" :class="probe.enabled ? 'translate-x-6' : 'translate-x-1'" />
            </button>
          </div>
        </div>
        <div class="mt-3 grid gap-2 text-xs text-gray-600 dark:text-gray-300 sm:grid-cols-3">
          <div>周期：{{ Math.round(probe.interval_seconds / 60) }} 分钟</div>
          <div>模型：{{ probe.model_id || '自动' }}</div>
          <div>命中账号：<span class="font-medium text-gray-900 dark:text-white">{{ probe.last_account_name || '—' }}</span><span v-if="probe.last_account_id">（#{{ probe.last_account_id }}）</span></div>
        </div>
        <div v-if="results[probe.probe_type]?.length" class="mt-3 space-y-1 border-t border-gray-100 pt-2 text-xs dark:border-dark-700">
          <div v-for="item in results[probe.probe_type].slice(0, 5)" :key="item.id" class="flex flex-wrap items-center justify-between gap-2">
            <span :class="item.status === 'success' ? 'text-emerald-600' : 'text-red-600'">{{ item.status === 'success' ? '通过' : '失败' }} · {{ item.summary || item.error_message }}</span>
            <span class="text-gray-500">账号 {{ item.account_name || `#${item.account_id || '—'}` }} · {{ formatTime(item.created_at) }}</span>
          </div>
        </div>
      </section>
    </div>
    <template #footer><button class="btn btn-secondary" @click="$emit('close')">关闭</button></template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import type { AdminGroup } from '@/types'
import { adminAPI } from '@/api/admin'
import type { GroupProbeConfig, GroupProbeResult } from '@/api/admin/groups'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ show: boolean; group: AdminGroup | null }>()
defineEmits<{ (event: 'close'): void }>()
const appStore = useAppStore()
const loading = ref(false)
const busy = ref<'candy' | 'fingerprint' | null>(null)
const probes = ref<GroupProbeConfig[]>([])
const results = ref<Record<string, GroupProbeResult[]>>({})

const load = async () => {
  if (!props.group) return
  loading.value = true
  try {
    probes.value = await adminAPI.groups.listProbes(props.group.id)
    for (const type of ['candy', 'fingerprint'] as const) results.value[type] = await adminAPI.groups.listProbeResults(props.group.id, type, 5)
  } catch (error) { appStore.showError(error instanceof Error ? error.message : '加载分组检测失败') } finally { loading.value = false }
}
const toggle = async (probe: GroupProbeConfig) => {
  if (!props.group) return
  try { const updated = await adminAPI.groups.updateProbe(props.group.id, probe.probe_type, { enabled: !probe.enabled, interval_seconds: probe.interval_seconds, model_id: probe.model_id }); Object.assign(probe, updated) } catch (error) { appStore.showError(error instanceof Error ? error.message : '保存检测配置失败') }
}
const run = async (type: 'candy' | 'fingerprint') => {
  if (!props.group) return
  busy.value = type
  try { await adminAPI.groups.runProbe(props.group.id, type); await load(); appStore.showSuccess('检测完成，已记录命中账号') } catch (error) { appStore.showError(error instanceof Error ? error.message : '检测失败') } finally { busy.value = null }
}
const formatTime = (value: string) => new Date(value).toLocaleString()
watch(() => [props.show, props.group?.id], ([show]) => { if (show) void load() }, { immediate: true })
</script>
