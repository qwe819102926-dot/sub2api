<template>
  <div class="recharge-backdrop" aria-hidden="true">
    <span
      v-for="(particle, index) in particles"
      :key="index"
      class="recharge-particle"
      :class="`recharge-particle--${particle.kind}`"
      :style="{
        '--x': `${particle.x}%`,
        '--y': `${particle.y}%`,
        '--size': `${particle.size}px`,
        '--angle': `${particle.angle}deg`,
        '--duration': `${7 + index % 6}s`,
        '--delay': `-${index * 1.31}s`
      }"
    >{{ particle.symbol }}</span>
  </div>
</template>

<script setup lang="ts">
const particles = [
  { kind: 'note', symbol: '¥', x: 7, y: 11, size: 59, angle: -26 },
  { kind: 'coin', symbol: '$', x: 35, y: 17, size: 44, angle: 17 },
  { kind: 'note', symbol: '€', x: 81, y: 12, size: 53, angle: 34 },
  { kind: 'coin', symbol: '¥', x: 89, y: 29, size: 42, angle: -18 },
  { kind: 'coin', symbol: '$', x: 3, y: 49, size: 52, angle: 23 },
  { kind: 'note', symbol: '€', x: 16, y: 57, size: 58, angle: -33 },
  { kind: 'coin', symbol: '¥', x: 27, y: 81, size: 39, angle: 20 },
  { kind: 'note', symbol: '$', x: 88, y: 87, size: 62, angle: -24 },
  { kind: 'coin', symbol: '€', x: 7, y: 93, size: 46, angle: -14 },
  { kind: 'note', symbol: '¥', x: 91, y: 68, size: 56, angle: 28 },
  { kind: 'coin', symbol: '$', x: 55, y: 6, size: 35, angle: -19 },
  { kind: 'note', symbol: '¥', x: 67, y: 92, size: 55, angle: 31 },
  { kind: 'glyph', symbol: '¥', x: 15, y: 17, size: 28, angle: 12 },
  { kind: 'coin', symbol: '$', x: 47, y: 26, size: 45, angle: -22 },
  { kind: 'note', symbol: '€', x: 13, y: 37, size: 54, angle: 60 },
  { kind: 'coin', symbol: '$', x: 44, y: 46, size: 44, angle: 27 },
  { kind: 'glyph', symbol: '$', x: 97, y: 19, size: 35, angle: 14 },
  { kind: 'coin', symbol: '¥', x: 94, y: 55, size: 46, angle: -23 },
  { kind: 'note', symbol: '$', x: 37, y: 65, size: 67, angle: -29 },
  { kind: 'glyph', symbol: '€', x: 19, y: 71, size: 27, angle: 23 },
  { kind: 'coin', symbol: '€', x: 48, y: 85, size: 48, angle: 41 },
  { kind: 'glyph', symbol: '¥', x: 94, y: 93, size: 32, angle: -15 },
  { kind: 'note', symbol: '$', x: 27, y: 93, size: 66, angle: 23 },
  { kind: 'coin', symbol: '¥', x: 74, y: 18, size: 37, angle: -25 },
]
</script>

<style scoped>
.recharge-backdrop {
  --print-line: rgb(177 119 53 / 0.22);
  --print-glow: #fbecd8;
  --grid-line: rgb(104 115 130 / 0.08);
  --copper: #9d5b2f;
  --jade: #247e70;
  --slate: #617088;
  position: absolute;
  z-index: 0;
  inset: 0;
  min-height: calc(100dvh - var(--app-header-height, 64px));
  overflow: hidden;
  pointer-events: none;
  background-color: #f9f7f3;
  background-image:
    radial-gradient(ellipse 50% 100% at 50% 0%, transparent 96%, var(--print-line) 99%, transparent),
    radial-gradient(ellipse 50% 100% at 50% 100%, transparent 96%, var(--print-line) 99%, transparent),
    linear-gradient(var(--grid-line) 1px, transparent 1px),
    linear-gradient(90deg, var(--grid-line) 1px, transparent 1px),
    radial-gradient(ellipse at 12% 12%, var(--print-glow), transparent 66%);
  background-position: 0 0, 89px 0, 0 0, 0 0, 0 0;
  background-size: 178px 50px, 178px 50px, 42px 42px, 42px 42px, auto;
}

:global(.dark) .recharge-backdrop {
  --print-line: rgb(243 183 104 / 0.23);
  --print-glow: #48301f;
  --grid-line: rgb(237 218 182 / 0.055);
  --copper: #d3a46d;
  --jade: #73b2a2;
  --slate: #acb6ce;
  background-color: #1e1b18;
}

.recharge-particle {
  position: absolute;
  top: var(--y);
  left: var(--x);
  display: grid;
  place-items: center;
  width: var(--size);
  color: var(--copper);
  font: 700 max(0.85rem, calc(var(--size) * 0.42))/1 Georgia, serif;
  opacity: 0.59;
  transform: translate(-50%, -50%) rotate(var(--angle));
  animation: recharge-float var(--duration) var(--delay) ease-in-out infinite alternate;
}

.recharge-particle:nth-child(3n + 2) { color: var(--jade); }
.recharge-particle:nth-child(5n + 3) { color: var(--slate); }

.recharge-particle--note,
.recharge-particle--coin {
  border: 3px double currentColor;
  background: color-mix(in srgb, currentColor 7%, transparent);
}

.recharge-particle--note {
  aspect-ratio: 1.85;
  border-radius: 0.2rem;
  font-size: calc(var(--size) * 0.27);
}

.recharge-particle--note::before {
  position: absolute;
  inset: 12% 26%;
  border: 1px solid currentColor;
  border-radius: 50%;
  content: '';
}

.recharge-particle--coin {
  aspect-ratio: 1;
  border-radius: 50%;
}

.recharge-particle--glyph {
  font-size: var(--size);
}

@keyframes recharge-float {
  0% { transform: translate(-65%, calc(-50% + 36px)) rotate(var(--angle)) scaleX(0.84); }
  48% { transform: translate(-10%, -50%) rotate(calc(var(--angle) + 24deg)) scaleX(0.64); }
  100% { transform: translate(-80%, calc(-50% - 53px)) rotate(calc(var(--angle) - 12deg)); }
}

@media (max-width: 47.99rem) {
  .recharge-particle:nth-child(n + 13) {
    display: none;
  }
}

@media (prefers-reduced-motion: reduce) {
  .recharge-particle {
    animation: none;
  }
}
</style>
