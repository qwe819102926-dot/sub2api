<template>
  <BaseDialog :show="show" :title="`分组检测 · ${group?.name || ''}`" width="wide" @close="emit('close')">
    <div v-if="loading" class="py-8 text-center text-sm text-gray-500">加载检测配置…</div>
    <div v-else class="space-y-4">
      <p class="rounded-lg bg-blue-50 p-3 text-xs text-blue-800 dark:bg-blue-950/20 dark:text-blue-200">色条从左到右由旧到新，绿色表示通过，橙色表示答错，红色表示接口异常。点击记录可查看详情。</p>
      <section v-for="probe in probes" :key="probe.probe_type" class="rounded-xl border border-gray-200 p-4 dark:border-dark-600">
        <div class="flex items-start justify-between gap-3">
          <GroupProbeStatus :config="probe" :type="probe.probe_type" :busy="busy !== null" @toggle="save(probe, !probe.enabled)" @open="openHistory(probe.probe_type, $event)" />
          <button class="btn btn-secondary text-xs" :disabled="busy !== null" @click="run(probe)">{{ busy === probe.probe_type ? '处理中…' : '立即测试' }}</button>
        </div>
        <div class="mt-3 flex flex-wrap items-center gap-2 text-xs">
          <label :for="`probe-model-${probe.probe_type}`">测试模型：</label>
          <Select :id="`probe-model-${probe.probe_type}`" v-model="modelDraft[probe.probe_type]" :options="modelOptions"
            :aria-label="`${probe.probe_type === 'candy' ? '糖果' : '指纹'}测试模型`" :searchable="true"
            search-placeholder="搜索模型名称" :disabled="busy !== null" class="min-w-48 flex-1" />
          <button class="btn btn-secondary text-xs" :disabled="busy !== null" @click="save(probe)">保存模型</button>
          <button class="btn btn-secondary text-xs" @click="openHistory(probe.probe_type)">查看历史</button>
        </div>
        <div v-if="historyType === probe.probe_type" class="mt-4 border-t border-gray-100 pt-3 dark:border-dark-600">
          <div class="mb-2 flex items-center justify-between text-xs">
            <span>最近 {{ results[probe.probe_type]?.length || 0 }} 条记录（最多 100 条）</span>
            <button class="text-gray-500" @click="historyType = null">收起</button>
          </div>
          <p v-if="historyLoading" class="text-xs text-gray-500">加载历史…</p>
          <p v-else-if="!results[probe.probe_type]?.length" class="text-xs text-gray-500">暂无检测记录</p>
          <div v-else class="max-h-64 space-y-1 overflow-y-auto">
            <button v-for="item in results[probe.probe_type]" :key="item.id" class="w-full rounded-lg p-2 text-left text-xs hover:bg-gray-50 dark:hover:bg-dark-700"
              :class="selected?.id === item.id ? 'bg-blue-50 dark:bg-dark-700' : ''" @click="selected = item">
              <div class="flex justify-between gap-3"><span :class="textClass(item)">{{ statusLabel(item) }} · {{ item.summary || item.error_message }}</span><span>{{ formatTime(item.created_at) }}</span></div>
              <div class="mt-1 text-gray-500">模型 {{ item.model_id || '—' }} · 账号 {{ item.account_name || '未命中' }}<span v-if="item.account_id">（#{{ item.account_id }}）</span></div>
            </button>
          </div>
          <div v-if="selected?.probe_type === probe.probe_type" class="mt-3 space-y-2 rounded-lg bg-gray-50 p-3 text-xs dark:bg-dark-800">
            <div class="font-medium">记录 #{{ selected.id }} · {{ formatTime(selected.created_at) }} · {{ selected.latency_ms }} ms</div>
            <div>请求模型：{{ selected.model_id || '—' }} · 命中账号：{{ selected.account_name || '未命中' }}<span v-if="selected.account_id">（#{{ selected.account_id }}）</span></div>
            <div v-if="selected.prediction">指纹预测：{{ selected.prediction }}<span v-if="selected.probability !== null"> · 置信度 {{ (selected.probability * 100).toFixed(1) }}%</span></div>
            <p v-if="selected.error_message" class="break-all text-red-600">{{ selected.error_message }}</p>
            <pre v-if="selected.response_text" class="max-h-48 overflow-auto whitespace-pre-wrap break-words">{{ selected.response_text }}</pre>
          </div>
        </div>
      </section>
    </div>
    <template #footer><button class="btn btn-secondary" @click="emit('close')">关闭</button></template>
  </BaseDialog>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import GroupProbeStatus from './GroupProbeStatus.vue'
import { statusLabel, textClass } from './groupProbeDisplay'
import type { AdminGroup } from '@/types'
import { adminAPI } from '@/api/admin'
import type { GroupProbeConfig, GroupProbeResult } from '@/api/admin/groups'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
type ProbeType = 'candy' | 'fingerprint'
const props = defineProps<{ show: boolean; group: AdminGroup | null; initialType?: ProbeType; initialResultId?: number }>()
const emit = defineEmits<{ close: []; updated: [] }>()
const appStore = useAppStore()
const loading = ref(false)
const busy = ref<ProbeType | null>(null)
const probes = ref<GroupProbeConfig[]>([])
const results = ref<Partial<Record<ProbeType, GroupProbeResult[]>>>({})
const modelDraft = ref<Record<ProbeType, string>>({ candy: '', fingerprint: '' })
const candidates = ref<string[]>([])
const historyType = ref<ProbeType | null>(null)
const historyLoading = ref(false)
const selected = ref<GroupProbeResult | null>(null)
const modelOptions = computed(() => [{ value: '', label: '自动选择' }, ...Array.from(new Set([...candidates.value, ...Object.values(modelDraft.value)].filter(Boolean))).map(value => ({ value, label: value }))])
let loadVersion = 0
const load = async () => {
  if (!props.group) return
  const id = props.group.id
  const version = ++loadVersion
  loading.value = true
  historyType.value = null
  selected.value = null
  results.value = {}
  try {
    const [configs, models] = await Promise.all([adminAPI.groups.listProbes(id), adminAPI.groups.getModelAllowlistCandidates(id, props.group.platform)])
    if (version !== loadVersion) return
    probes.value = configs
    candidates.value = models
    for (const config of configs) modelDraft.value[config.probe_type] = config.model_id || ''
    if (props.initialType) await openHistory(props.initialType, props.initialResultId)
  } catch (error) { appStore.showError(extractApiErrorMessage(error, '加载分组检测失败')) }
  finally { if (version === loadVersion) loading.value = false }
}
const persist = async (probe: GroupProbeConfig, enabled = probe.enabled) => {
  if (!props.group) throw new Error('未选择分组')
  const updated = await adminAPI.groups.updateProbe(props.group.id, probe.probe_type, { enabled, interval_seconds: probe.interval_seconds, model_id: modelDraft.value[probe.probe_type].trim() })
  Object.assign(probe, updated)
  emit('updated')
}
const save = async (probe: GroupProbeConfig, enabled = probe.enabled) => {
  busy.value = probe.probe_type
  try { await persist(probe, enabled); appStore.showSuccess('检测配置已保存') }
  catch (error) { appStore.showError(extractApiErrorMessage(error, '保存检测配置失败')) }
  finally { busy.value = null }
}
const openHistory = async (type: ProbeType, target?: GroupProbeResult | number) => {
  if (!props.group) return
  const id = props.group.id
  historyType.value = type
  historyLoading.value = true
  selected.value = null
  try {
    const items = await adminAPI.groups.listProbeResults(id, type, 100)
    if (id !== props.group?.id || historyType.value !== type) return
    results.value[type] = items
    const targetId = typeof target === 'number' ? target : target?.id
    selected.value = items.find(item => item.id === targetId) || items[0] || null
  } catch (error) { appStore.showError(extractApiErrorMessage(error, '加载历史失败')) }
  finally { historyLoading.value = false }
}
const run = async (probe: GroupProbeConfig) => {
  if (!props.group) return
  busy.value = probe.probe_type
  try {
    await persist(probe)
    const result = await adminAPI.groups.runProbe(props.group.id, probe.probe_type)
    probes.value = await adminAPI.groups.listProbes(props.group.id)
    await openHistory(probe.probe_type, result)
    emit('updated')
    if (result.status === 'success') appStore.showSuccess('检测通过，已记录命中账号')
    else appStore.showError(result.error_message || result.summary || '检测未通过')
  } catch (error) { appStore.showError(extractApiErrorMessage(error, '检测失败')) }
  finally { busy.value = null }
}
const formatTime = (value: string) => new Date(value).toLocaleString()
watch(() => [props.show, props.group?.id], ([show]) => { if (show) void load(); else loadVersion++ }, { immediate: true })
</script>
