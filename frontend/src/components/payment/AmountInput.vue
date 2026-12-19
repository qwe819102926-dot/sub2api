<template>
  <div class="space-y-4">
    <!-- Quick Amount Buttons -->
    <div v-if="filteredAmounts.length">
      <h2 class="mb-2.5 text-base font-semibold text-gray-900 dark:text-white">
        {{ t('payment.quickAmounts') }}
      </h2>
      <div class="grid grid-cols-3 gap-2">
        <button
          v-for="amt in filteredAmounts"
          :key="amt"
          type="button"
          :class="[
            'min-w-0 rounded-xl border px-1.5 py-2.5 text-center font-medium transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-600 sm:px-2',
            modelValue === amt
              ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-900/40 dark:text-primary-300'
              : 'border-gray-200 bg-white text-gray-700 hover:border-gray-300 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200 dark:hover:border-dark-500',
          ]"
          :aria-pressed="modelValue === amt"
          @click="selectAmount(amt)"
        >
          <span class="flex flex-wrap items-center justify-center gap-x-1.5">
            <span class="text-base font-semibold tabular-nums">{{ amt }}</span>
            <span v-if="bonusFor(amt) > 0" class="rounded bg-amber-100 px-1 py-0.5 text-[10px] font-semibold leading-none text-amber-800 dark:bg-amber-900/40 dark:text-amber-300">{{ t('payment.activities.giftBadge') }}</span>
          </span>
          <span class="mt-0.5 flex flex-wrap items-center justify-center gap-x-1 gap-y-0.5 break-words text-xs text-gray-600 dark:text-gray-400">
            <span class="min-w-0">{{ t('payment.activities.quickAmountSummary', { total: (amt * multiplier).toFixed(2) }) }}</span>
            <span v-if="bonusFor(amt) > 0" class="min-w-0 text-amber-700 dark:text-amber-300">{{ t('payment.activities.quickAmountBonus', { amount: bonusFor(amt).toFixed(2) }) }}</span>
            <span v-if="lotteryThreshold > 0" class="min-w-0">{{ t('payment.activities.quickAmountDraws', { draws: Math.floor(amt / lotteryThreshold) }) }}</span>
          </span>
        </button>
      </div>
    </div>

    <!-- Custom Amount Input -->
    <div>
      <label :for="inputId" class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
        {{ t('payment.customAmount') }}
      </label>
      <div class="relative">
        <span aria-hidden="true" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-500 dark:text-gray-400">
          $
        </span>
        <input
          :id="inputId"
          type="text"
          inputmode="decimal"
          :value="customText"
          :placeholder="placeholderText"
          class="input w-full py-3 pl-8 pr-4"
          @input="handleInput"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { RewardTier } from '@/types/payment'

const props = withDefaults(defineProps<{
  amounts?: number[]
  modelValue: number | null
  min?: number
  max?: number
  rewardTiers?: RewardTier[]
  lotteryThreshold?: number
  multiplier?: number
}>(), {
  amounts: () => [10, 20, 50],
  min: 0,
  max: 0,
  rewardTiers: () => [],
  lotteryThreshold: 0,
  multiplier: 1.1,
})

const emit = defineEmits<{
  'update:modelValue': [value: number | null]
}>()

const { t } = useI18n()
const inputId = useId()

const customText = ref('')

// 0 = no limit
const filteredAmounts = computed(() =>
  props.amounts.filter((a) => (props.min <= 0 || a >= props.min) && (props.max <= 0 || a <= props.max))
)

const placeholderText = computed(() => {
  if (props.min > 0 && props.max > 0) return `${props.min} - ${props.max}`
  if (props.min > 0) return `≥ ${props.min}`
  if (props.max > 0) return `≤ ${props.max}`
  return t('payment.enterAmount')
})

const lotteryThreshold = computed(() => props.lotteryThreshold > 0 ? props.lotteryThreshold : 0)
const multiplier = computed(() => props.multiplier > 0 ? props.multiplier : 1.1)

function bonusFor(amount: number): number {
  return props.rewardTiers.reduce((bonus, tier) => amount >= tier.threshold ? tier.bonus : bonus, 0)
}

const AMOUNT_PATTERN = /^\d*(\.\d{0,2})?$/

function selectAmount(amt: number) {
  customText.value = String(amt)
  emit('update:modelValue', amt)
}

function handleInput(e: Event) {
  const val = (e.target as HTMLInputElement).value
  if (!AMOUNT_PATTERN.test(val)) return
  customText.value = val
  if (val === '') {
    emit('update:modelValue', null)
    return
  }
  const num = parseFloat(val)
  if (!isNaN(num) && num > 0) {
    emit('update:modelValue', num)
  } else {
    emit('update:modelValue', null)
  }
}

watch(() => props.modelValue, (v) => {
  if (v !== null && String(v) !== customText.value) {
    customText.value = String(v)
  }
}, { immediate: true })
</script>
