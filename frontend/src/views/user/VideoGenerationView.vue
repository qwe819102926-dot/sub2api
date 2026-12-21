<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-5">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="text-2xl font-bold tracking-tight text-gray-900 dark:text-white">{{ t('videoGeneration.title') }}</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">Muse Video 2.0</p>
        </div>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="loadingKeys || submitting" @click="loadKeys">
          <Icon name="refresh" size="sm" class="mr-1.5" :class="{ 'animate-spin': loadingKeys }" />
          {{ t('common.refresh') }}
        </button>
      </header>

      <p v-if="keyError" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-800 dark:bg-red-950/30 dark:text-red-300" role="alert">{{ keyError }}</p>
      <div v-else-if="!loadingKeys && !generationKeys.length" class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-100">
        <p>{{ t('videoGeneration.noKeys') }}</p>
        <RouterLink to="/keys" class="font-semibold underline underline-offset-4">{{ t('videoGeneration.createKey') }}</RouterLink>
      </div>

      <div class="grid items-start gap-5 lg:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)]">
        <form class="space-y-5 rounded-2xl border border-gray-200 bg-white p-5 shadow-sm dark:border-dark-700 dark:bg-dark-900 sm:p-6" @submit.prevent="submit">
          <label class="block">
            <span class="input-label">{{ t('videoGeneration.apiKey') }}</span>
            <select v-model.number="selectedKeyId" class="input" :disabled="loadingKeys || submitting || !generationKeys.length" required>
              <option v-if="loadingKeys" :value="0">{{ t('videoGeneration.loadingKeys') }}</option>
              <option v-else-if="!generationKeys.length" :value="0">—</option>
              <option v-for="key in generationKeys" :key="key.id" :value="key.id">{{ key.name }} · {{ key.group?.name }}</option>
            </select>
          </label>

          <label class="block">
            <span class="input-label">{{ t('videoGeneration.prompt') }}</span>
            <textarea v-model="prompt" rows="5" required class="input resize-y" :placeholder="t('videoGeneration.promptPlaceholder')" />
          </label>

          <label class="block">
            <span class="input-label">{{ t('videoGeneration.referenceImage') }}</span>
            <input v-model.trim="imageURL" type="url" pattern="https://.+" class="input" placeholder="https://" />
            <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">{{ t('videoGeneration.referenceHint') }}</span>
          </label>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <label>
              <span class="input-label">{{ t('videoGeneration.duration') }}</span>
              <input v-model.number="duration" type="number" min="4" max="30" step="1" required class="input" />
            </label>
            <label>
              <span class="input-label">{{ t('videoGeneration.aspectRatio') }}</span>
              <select v-model="aspectRatio" class="input">
                <option v-for="ratio in aspectRatios" :key="ratio">{{ ratio }}</option>
              </select>
            </label>
            <label>
              <span class="input-label">{{ t('videoGeneration.resolution') }}</span>
              <select v-model="resolution" class="input">
                <option value="720p">720p</option>
                <option value="1080p">1080p</option>
              </select>
            </label>
          </div>

          <div class="flex flex-wrap items-center justify-between gap-3 border-t border-gray-100 pt-4 dark:border-dark-700">
            <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('videoGeneration.billing') }}</p>
            <button type="submit" class="btn btn-primary" :disabled="!canSubmit">
              <Icon :name="submitting ? 'refresh' : 'videoCamera'" size="sm" class="mr-2" :class="{ 'animate-spin': submitting }" />
              {{ t(submitting ? 'videoGeneration.status.submitting' : 'videoGeneration.generate') }}
            </button>
          </div>
          <p v-if="submitError" class="break-words rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800 dark:bg-red-950/30 dark:text-red-300" role="alert">{{ submitError }}</p>
        </form>

        <section class="overflow-hidden rounded-2xl border border-gray-200 bg-white shadow-sm dark:border-dark-700 dark:bg-dark-900" aria-labelledby="video-preview-title">
          <div class="flex flex-wrap items-center justify-between gap-3 px-5 py-4 sm:px-6">
            <h2 id="video-preview-title" class="font-semibold text-gray-900 dark:text-white">{{ t('videoGeneration.result') }}</h2>
            <a v-if="previewURL" :href="previewURL" :download="filename" class="btn btn-secondary btn-sm">
              <Icon name="download" size="sm" class="mr-1.5" />{{ t('videoGeneration.download') }}
            </a>
          </div>

          <div class="mx-5 overflow-hidden rounded-xl bg-gray-950 text-white sm:mx-6">
            <video v-if="previewURL" :src="previewURL" controls playsinline class="mx-auto block max-h-[65vh] w-full" />
            <div v-else class="flex aspect-video min-h-52 flex-col items-center justify-center gap-3 px-6 text-center" role="status">
              <Icon :name="submitting || loadingVideo ? 'refresh' : 'videoCamera'" size="xl" class="text-gray-400" :class="{ 'animate-spin': submitting || loadingVideo }" />
              <p v-if="loadingVideo" class="text-sm text-gray-300">{{ t('videoGeneration.loadingVideo') }}</p>
              <p v-else-if="statusLabel" class="text-sm font-medium">{{ statusLabel }}</p>
              <p v-else class="text-sm text-gray-400">{{ t('videoGeneration.empty') }}</p>
              <progress v-if="pending && task" :value="task.progress" max="100" :aria-label="statusLabel" class="h-1.5 w-full max-w-48 accent-primary-500" />
              <p v-if="pending && task?.phase === 'upstream_busy'" class="text-sm text-gray-300">{{ t('videoGeneration.upstreamBusy') }}</p>
            </div>
          </div>

          <div class="space-y-3 px-5 py-4 text-sm sm:px-6">
            <p v-if="activeTask" class="break-all text-xs text-gray-500 dark:text-gray-400">{{ t('videoGeneration.taskId') }} <span class="font-mono">{{ activeTask.taskId }}</span></p>
            <p v-if="statusError || (task?.status === 'failed' && task.error) || previewError" class="break-words text-red-700 dark:text-red-300" role="alert">{{ statusError || task?.error || previewError }}</p>
            <div v-if="pending && statusError" class="flex flex-wrap gap-2">
              <button type="button" class="btn btn-secondary btn-sm" :disabled="loadingKeys || checking" @click="resumeStatus">{{ t('videoGeneration.retryStatus') }}</button>
              <button type="button" class="btn btn-secondary btn-sm" :disabled="checking" @click="dismissTask">{{ t('videoGeneration.dismissTask') }}</button>
            </div>
            <button v-if="task?.status === 'completed' && !previewURL && !loadingVideo" type="button" class="btn btn-secondary btn-sm" @click="loadPreview">
              {{ t('videoGeneration.retryPreview') }}
            </button>
          </div>
        </section>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { keysAPI } from '@/api/keys'
import { createVideoTask, getVideoContent, getVideoTask, VideoRequestError, type VideoTask } from '@/api/videoGeneration'
import Icon from '@/components/icons/Icon.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAuthStore } from '@/stores/auth'
import type { ApiKey } from '@/types'

interface TaskReference { taskId: string; keyId: number }

const { t } = useI18n()
const auth = useAuthStore()
const aspectRatios = ['16:9', '9:16', '1:1', '4:3', '3:4', '21:9']
const requestLifetime = new AbortController()
const keys = ref<ApiKey[]>([])
const selectedKeyId = ref(0)
const loadingKeys = ref(true)
const keyError = ref('')
const submitError = ref('')
const statusError = ref('')
const previewError = ref('')
const prompt = ref('')
const imageURL = ref('')
const duration = ref(6)
const aspectRatio = ref('16:9')
const resolution = ref<'720p' | '1080p'>('720p')
const activeTask = ref<TaskReference | null>(null)
const task = ref<VideoTask | null>(null)
const submitting = ref(false)
const checking = ref(false)
const loadingVideo = ref(false)
const previewURL = ref('')
let pollTimer: number | undefined
let pollFailures = 0

const storageKey = computed(() => auth.user ? `sub2api:muse:last-task:${auth.user.id}` : null)
const generationKeys = computed(() => keys.value.filter(key => key.status === 'active' &&
  (!key.expires_at || Date.parse(key.expires_at) > Date.now())))
const selectedKey = computed(() => generationKeys.value.find(key => key.id === selectedKeyId.value))
const taskKey = computed(() => keys.value.find(key => key.id === activeTask.value?.keyId))
const pending = computed(() => !!activeTask.value && task.value?.status !== 'completed' && task.value?.status !== 'failed')
const canSubmit = computed(() => !!selectedKey.value && !loadingKeys.value && !submitting.value && !pending.value && !loadingVideo.value &&
  !!prompt.value.trim() && Number.isInteger(duration.value) && duration.value >= 4 && duration.value <= 30 &&
  (!imageURL.value || imageURL.value.startsWith('https://')))
const statusLabel = computed(() => {
  const status = submitting.value ? 'submitting' : task.value?.status ?? (activeTask.value ? 'queued' : null)
  return status ? t(`videoGeneration.status.${status}`) : ''
})
const filename = computed(() => `muse-${activeTask.value?.taskId ?? 'video'}.mp4`)

onMounted(async () => {
  if (storageKey.value) {
    try {
      const saved = JSON.parse(window.localStorage.getItem(storageKey.value) ?? 'null')
      if (saved && typeof saved.taskId === 'string' && /^task_[a-zA-Z0-9_-]+$/.test(saved.taskId) && Number.isSafeInteger(saved.keyId)) {
        activeTask.value = saved
      }
    } catch { /* Browsers can disable storage. */ }
  }
  await loadKeys()
})

onBeforeUnmount(() => {
  requestLifetime.abort()
  window.clearTimeout(pollTimer)
  clearPreview()
})

async function loadKeys() {
  loadingKeys.value = true
  keyError.value = ''
  const available: ApiKey[] = []
  try {
    for (let page = 1; ; page += 1) {
      const result = await keysAPI.list(page, 100, undefined, { signal: requestLifetime.signal })
      available.push(...result.items.filter(key => key.group?.platform === 'muse' && key.key &&
        (key.status === 'active' || key.status === 'quota_exhausted')))
      if (!result.items.length || page >= result.pages) break
    }
    keys.value = available
    if (!selectedKey.value) selectedKeyId.value = generationKeys.value[0]?.id ?? 0
  } catch (error) {
    if (!requestLifetime.signal.aborted) keyError.value = errorMessage(error)
  } finally {
    loadingKeys.value = false
  }
  if (!requestLifetime.signal.aborted && pending.value) resumeStatus()
}

function errorMessage(error: unknown) {
  return error instanceof Error ? error.message : t('common.unknownError')
}

function rememberTask(taskId: string, keyId: number) {
  activeTask.value = { taskId, keyId }
  if (storageKey.value) {
    try { window.localStorage.setItem(storageKey.value, JSON.stringify(activeTask.value)) } catch { /* Optional restore. */ }
  }
}

function forgetTask() {
  activeTask.value = null
  if (storageKey.value) {
    try { window.localStorage.removeItem(storageKey.value) } catch { /* Optional restore. */ }
  }
}

function dismissTask() {
  window.clearTimeout(pollTimer)
  forgetTask()
  clearResult()
}

async function submit() {
  const key = selectedKey.value
  if (!key || !canSubmit.value) return
  submitting.value = true
  submitError.value = ''
  try {
    const created = await createVideoTask(key.key, {
      prompt: prompt.value.trim(), duration: duration.value, aspect_ratio: aspectRatio.value,
      resolution: resolution.value, ...(imageURL.value ? { image_url: imageURL.value } : {})
    }, requestLifetime.signal)
    if (requestLifetime.signal.aborted) return
    clearResult()
    task.value = created
    rememberTask(created.id, key.id)
    if (created.status === 'completed') void loadPreview()
    if (pending.value) scheduleStatus()
  } catch (error) {
    if (requestLifetime.signal.aborted) return
    if (error instanceof VideoRequestError && error.taskId && /^task_[a-zA-Z0-9_-]+$/.test(error.taskId)) {
      clearResult()
      rememberTask(error.taskId, key.id)
      resumeStatus()
    } else {
      submitError.value = error instanceof VideoRequestError && error.status < 500
        ? errorMessage(error) : t('videoGeneration.submitUnknown')
    }
  } finally {
    submitting.value = false
  }
}

function clearResult() {
  task.value = null
  statusError.value = ''
  previewError.value = ''
  pollFailures = 0
  clearPreview()
}

function scheduleStatus() {
  window.clearTimeout(pollTimer)
  pollTimer = window.setTimeout(checkStatus, 4000)
}

function resumeStatus() {
  window.clearTimeout(pollTimer)
  pollFailures = 0
  void checkStatus()
}

async function checkStatus() {
  const current = activeTask.value
  const key = taskKey.value
  if (!current || !pending.value || checking.value) return
  if (!key) {
    statusError.value = t('videoGeneration.keyUnavailable')
    return
  }
  checking.value = true
  statusError.value = ''
  try {
    const updated = await getVideoTask(key.key, current.taskId, requestLifetime.signal)
    if (requestLifetime.signal.aborted) return
    task.value = updated
    pollFailures = 0
    if (updated.status === 'completed') void loadPreview()
    else if (pending.value) scheduleStatus()
  } catch (error) {
    if (requestLifetime.signal.aborted) return
    if (error instanceof VideoRequestError && error.status === 404) {
      statusError.value = error.message
      forgetTask()
    } else if ((!(error instanceof VideoRequestError) || error.status >= 500 || error.status === 429) && ++pollFailures < 3) {
      scheduleStatus()
    } else {
      statusError.value = error instanceof VideoRequestError && error.status < 500
        ? error.message : t('videoGeneration.interrupted')
    }
  } finally {
    checking.value = false
  }
}

async function loadPreview() {
  const current = activeTask.value
  const key = taskKey.value
  if (!current || task.value?.status !== 'completed' || loadingVideo.value) return
  if (!key) {
    previewError.value = t('videoGeneration.keyUnavailable')
    return
  }
  loadingVideo.value = true
  previewError.value = ''
  try {
    const blob = await getVideoContent(key.key, current.taskId, requestLifetime.signal)
    if (!requestLifetime.signal.aborted && activeTask.value?.taskId === current.taskId) {
      clearPreview()
      previewURL.value = URL.createObjectURL(blob)
    }
  } catch (error) {
    if (!requestLifetime.signal.aborted && activeTask.value?.taskId === current.taskId) previewError.value = errorMessage(error)
  } finally {
    loadingVideo.value = false
  }
}

function clearPreview() {
  if (previewURL.value) URL.revokeObjectURL(previewURL.value)
  previewURL.value = ''
}
</script>
