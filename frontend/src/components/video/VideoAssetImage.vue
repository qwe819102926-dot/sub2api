<template>
  <img v-if="url" :src="url" :alt="name" class="h-full w-full object-cover" />
  <span v-else class="text-xs text-gray-400">{{ name }}</span>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { videoWorkbenchAPI } from '@/api/videoWorkbench'
const props = defineProps<{ id: string; name: string }>()
const url = ref('')
let version = 0
watch(
  () => props.id,
  async (id) => {
    const current = ++version
    if (url.value) URL.revokeObjectURL(url.value)
    url.value = ''
    try {
      const blob = await videoWorkbenchAPI.assetContent(id)
      if (current === version) url.value = URL.createObjectURL(blob)
    } catch {
      /* Display the asset name when its image cannot load. */
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  version++
  if (url.value) URL.revokeObjectURL(url.value)
})
</script>
