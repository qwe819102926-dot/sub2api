<template>
  <div class="min-w-48 space-y-1.5 text-xs">
    <button type="button" class="flex items-center gap-1.5 text-left font-medium" :class="textClass(latest)" @click="emit('open')">
      <span class="h-2 w-2 rounded-full" :class="colorClass(latest)" />
      {{ type === 'candy' ? '糖果检测' : '指纹检测' }} · {{ statusLabel(latest) }}
    </button>
    <div class="text-gray-500 dark:text-gray-400">近 {{ recent.length }} 次 · 通过 {{ passed }}/{{ recent.length }} · 异常 {{ errors }}</div>
    <div class="flex gap-1" aria-label="最近五次检测，左旧右新">
      <button v-for="(item, index) in bars" :key="item?.id ?? `empty-${index}`" type="button"
        class="h-2 w-6 rounded-full transition-opacity hover:opacity-70 disabled:cursor-default"
        :class="colorClass(item)" :disabled="!item" :title="item ? historyTitle(item) : '暂无记录'"
        :aria-label="item ? historyTitle(item) : '暂无记录'" @click="emit('open', item!)" />
    </div>
    <div v-if="latest" class="max-w-60 truncate text-gray-500 dark:text-gray-400" :title="historyTitle(latest)">
      {{ latest.model_id }} · {{ latest.account_name || '未命中账号' }}<span v-if="latest.account_id">（#{{ latest.account_id }}）</span>
    </div>
    <button type="button" class="flex items-center gap-2 text-gray-500 dark:text-gray-400 disabled:opacity-50" :disabled="busy" @click="emit('toggle')">
      <span role="switch" :aria-checked="config?.enabled || false" :aria-label="`${type === 'candy' ? '糖果' : '指纹'}定时检测`"
        class="relative inline-flex h-5 w-9 rounded-full" :class="config?.enabled ? 'bg-black dark:bg-primary-500' : 'bg-gray-300 dark:bg-dark-600'">
        <span class="absolute top-0.5 h-4 w-4 rounded-full bg-white transition-transform" :class="config?.enabled ? 'translate-x-4' : 'translate-x-0.5'" />
      </span>
      {{ config?.enabled ? '每' : '未开启 · 每' }} {{ Math.round((config?.interval_seconds || 1800) / 60) }} 分钟
    </button>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import type { GroupProbeConfig, GroupProbeResult } from '@/api/admin/groups'
import { colorClass, statusLabel, historyTitle, textClass } from './groupProbeDisplay'
const props = defineProps<{ config?: GroupProbeConfig; type: 'candy' | 'fingerprint'; busy?: boolean }>()
const emit = defineEmits<{ open: [result?: GroupProbeResult]; toggle: [] }>()
const recent = computed(() => props.config?.recent_results || [])
const latest = computed(() => recent.value[0])
const passed = computed(() => recent.value.filter(item => item.status === 'success').length)
const errors = computed(() => recent.value.filter(item => !!item.error_message).length)
const bars = computed(() => [...Array(Math.max(0, 5 - recent.value.length)).fill(null), ...recent.value.slice(0, 5).reverse()] as (GroupProbeResult | null)[])
</script>
