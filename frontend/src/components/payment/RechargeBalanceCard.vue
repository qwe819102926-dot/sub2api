<template>
  <div class="recharge-card-frame" @pointermove="moveReflection" @pointerleave="resetReflection">
    <section class="recharge-balance">
      <div class="recharge-ribbon" aria-hidden="true"></div>
      <div class="flex min-w-0 items-center gap-3 sm:gap-4">
        <span class="recharge-chip" aria-hidden="true"></span>
        <p v-if="brand" class="recharge-brand min-w-0 break-words">{{ brand }}</p>
      </div>
      <div>
        <h2 class="flex flex-wrap items-center gap-2 text-sm font-semibold sm:text-base">
          {{ t('payment.currentBalance') }}
          <span class="rounded-full border border-[#c99b59]/60 bg-[#342615] px-2 py-0.5 text-[11px] font-semibold leading-none">USD</span>
        </h2>
        <p class="recharge-balance-value mt-2 tabular-nums">{{ balance }}</p>
      </div>
      <div class="recharge-card-rule" aria-hidden="true"></div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{
  brand?: string
  balance: string
}>()

const { t } = useI18n()

function moveReflection(event: PointerEvent) {
  if (event.pointerType !== 'mouse' || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return

  const frame = event.currentTarget as HTMLElement
  const bounds = frame.getBoundingClientRect()
  const x = (event.clientX - bounds.left) / bounds.width
  const y = (event.clientY - bounds.top) / bounds.height

  frame.style.setProperty('--reflection-x', `${x * 100}%`)
  frame.style.setProperty('--reflection-y', `${y * 100}%`)
  frame.style.setProperty('--card-tilt', `perspective(75rem) rotateX(${(0.5 - y) * 5}deg) rotateY(${(x - 0.5) * 7}deg)`)
}

function resetReflection(event: PointerEvent) {
  const frame = event.currentTarget as HTMLElement
  frame.style.removeProperty('--reflection-x')
  frame.style.removeProperty('--reflection-y')
  frame.style.removeProperty('--card-tilt')
}
</script>

<style scoped>
.recharge-card-frame {
  container-type: inline-size;
}

.recharge-balance {
  position: relative;
  isolation: isolate;
  display: flex;
  width: 100%;
  min-height: 14rem;
  aspect-ratio: 1.61;
  flex-direction: column;
  justify-content: space-between;
  gap: clamp(1.125rem, 3cqi, 2.5rem);
  overflow: hidden;
  padding: clamp(1.125rem, 5.5cqi, 2.25rem);
  border: 1px solid #cfa25f;
  border-radius: 1.5rem;
  background:
    radial-gradient(ellipse at var(--reflection-x, 72%) var(--reflection-y, 1%), rgb(210 153 69 / 0.39), transparent 58%),
    linear-gradient(138deg, #100e0e 23%, #23180f 68%, #0f0d0c);
  box-shadow:
    inset 0 0 0 2px rgb(234 189 108 / 0.24),
    inset 0 0 22px rgb(173 106 33 / 0.15),
    0 20px 36px -20px rgb(54 29 12 / 0.78);
  color: #f5dea9;
  transform: var(--card-tilt, none);
  transition: transform 220ms ease-out;
}

.recharge-balance::before {
  position: absolute;
  inset: 3px;
  z-index: -1;
  border: 1px solid rgb(244 208 141 / 0.3);
  border-radius: calc(1.5rem - 4px);
  background: radial-gradient(ellipse at center top, rgb(255 227 166 / 0.14), transparent 62%) top right / 65% 5px no-repeat;
  content: '';
  pointer-events: none;
}

.recharge-balance::after {
  position: absolute;
  z-index: -1;
  inset: 0;
  background: linear-gradient(112deg, transparent 25%, rgb(255 209 131 / 0.07) 42%, rgb(255 231 170 / 0.28) 49%, transparent 65%);
  animation: recharge-card-sweep 6.5s -0.8s ease-in-out infinite;
  content: '';
  pointer-events: none;
}

@keyframes recharge-card-sweep {
  0% { transform: translateX(-100%); opacity: 0; }
  11% { opacity: 1; }
  42% { transform: translateX(100%); opacity: 1; }
  54%, 100% { transform: translateX(100%); opacity: 0; }
}

.recharge-ribbon {
  position: absolute;
  z-index: -2;
  right: -19%;
  bottom: -35%;
  width: 117%;
  height: 62%;
  transform: rotate(-14deg);
  border-top: 1px solid #ac713a;
  border-radius: 74% 39% 0 0;
  background:
    linear-gradient(169deg, rgb(255 235 183 / 0.45), transparent 35%),
    linear-gradient(23deg, #1c100b 32%, #71431e 61%, #d4a363 80%, #8b592c 94%);
  box-shadow: 0 -3px 13px rgb(232 155 68 / 0.14), inset 0 3px 9px rgb(255 220 150 / 0.28);
}

.recharge-ribbon::before,
.recharge-ribbon::after {
  position: absolute;
  content: '';
}

.recharge-ribbon::before {
  inset: -21% -1% 38% -9%;
  border-top: 2px solid #dca96d;
  border-radius: 76% 40% 0 0;
  mask-image: linear-gradient(90deg, transparent 5%, #000 55%);
}

.recharge-ribbon::after {
  top: -53%;
  right: 1%;
  width: 73%;
  height: 65%;
  border-radius: 76% 28% 55% 45%;
  background: radial-gradient(circle, rgb(231 167 81 / 0.52) 0.55px, transparent 1.2px) 0 0 / 6px 6px;
  mask-image: linear-gradient(70deg, transparent 20%, #000 84%);
}

.recharge-chip {
  position: relative;
  display: block;
  width: clamp(2.5rem, 10cqi, 3.75rem);
  aspect-ratio: 1.28;
  flex: none;
  border: 1px solid #e5ba72;
  border-radius: 0.5rem;
  background:
    linear-gradient(90deg, transparent 48%, rgb(109 65 28 / 0.68) 49% 51%, transparent 52%),
    repeating-linear-gradient(0deg, transparent 0 28%, rgb(109 65 28 / 0.68) 29% 32%, transparent 33% 36%),
    linear-gradient(142deg, #a56c29, #ffdf9c 34%, #bd843e 59%, #efd09a);
  box-shadow: inset 0 0 0 2px rgb(255 231 166 / 0.32), 0 3px 8px rgb(0 0 0 / 0.45);
}

.recharge-chip::after {
  position: absolute;
  inset: 25% 28%;
  border: 1px solid rgb(109 65 28 / 0.7);
  border-radius: 0.25rem;
  background: linear-gradient(140deg, #f6d599, #b57c38, #e3b777);
  content: '';
}

.recharge-brand {
  padding-left: clamp(0.625rem, 3cqi, 1rem);
  border-left: 1px solid rgb(204 156 89 / 0.62);
  font: 700 clamp(1.25rem, 5.5cqi, 2.15rem)/1.15 Georgia, 'Songti SC', serif;
  letter-spacing: 0.025em;
}

.recharge-balance-value {
  color: #ffe2a3;
  font: 700 clamp(1.5rem, 10.2cqi, 4rem)/1.05 Georgia, 'Times New Roman', serif;
  letter-spacing: -0.035em;
  overflow-wrap: anywhere;
  text-shadow: 0 3px 12px rgb(0 0 0 / 0.35);
}

@supports (background-clip: text) {
  .recharge-balance-value {
    background: linear-gradient(#fff0c7 12%, #ffe0a1 50%, #dca65c 94%);
    background-clip: text;
    color: transparent;
    text-shadow: none;
  }
}

.recharge-card-rule {
  width: 42%;
  height: 1px;
  background: linear-gradient(90deg, #e4b566, rgb(201 144 67 / 0));
}

@media (prefers-reduced-motion: reduce) {
  .recharge-balance {
    transform: none;
    transition: none;
  }

  .recharge-balance::after {
    animation: none;
    opacity: 0;
  }
}
</style>
