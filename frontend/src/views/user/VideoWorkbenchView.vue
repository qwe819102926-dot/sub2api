<template>
  <AppLayout>
    <div class="mx-auto max-w-[1600px] space-y-5">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="text-2xl font-bold text-gray-900 dark:text-white">
            {{ t('videoWorkbench.title') }}
          </h1>
          <p class="mt-1 text-sm text-gray-500">Muse Video 2.0</p>
        </div>
        <button
          class="btn btn-secondary btn-sm"
          :disabled="loading || batchRunning"
          @click="refresh"
        >
          <Icon name="refresh" size="sm" class="mr-2" />{{
            t('videoWorkbench.refresh')
          }}
        </button>
      </header>
      <p
        v-if="error"
        role="alert"
        class="rounded-xl bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300"
      >
        {{ error }}
      </p>
      <p
        v-if="!loading && !activeKeys.length"
        class="rounded-xl bg-amber-50 p-3 text-sm dark:bg-amber-950/30"
      >
        {{ t('videoGeneration.noKeys') }}
        <RouterLink to="/keys" class="font-semibold underline">{{
          t('videoGeneration.createKey')
        }}</RouterLink>
      </p>

      <div
        class="grid items-start gap-5 xl:grid-cols-[250px_minmax(330px,1fr)_minmax(340px,1.15fr)]"
      >
        <aside class="workbench-panel space-y-4 p-4">
          <div class="flex items-center justify-between gap-2">
            <h2 class="font-semibold">{{ t('videoWorkbench.projects') }}</h2>
            <button
              data-testid="new-project"
              class="btn btn-secondary btn-sm"
              :disabled="busy"
              @click="newProject"
            >
              {{ t('videoWorkbench.newProject') }}
            </button>
          </div>
          <select
            v-model="projectChoice"
            class="input"
            :aria-label="t('videoWorkbench.projects')"
            :disabled="busy"
            @change="selectProject"
          >
            <option value="" disabled>—</option>
            <option v-for="item in projects" :key="item.id" :value="item.id">
              {{ item.name }}
            </option>
          </select>
          <template v-if="project">
            <div
              class="flex items-center justify-between border-t border-gray-100 pt-4 dark:border-dark-700"
            >
              <h2 class="font-semibold">{{ t('videoWorkbench.shots') }}</h2>
              <button
                data-testid="add-shot"
                class="rounded-lg p-2 hover:bg-gray-100 dark:hover:bg-dark-700"
                :aria-label="t('videoWorkbench.addShot')"
                :disabled="busy || project.shots.length >= 100"
                @click="addShot"
              >
                <Icon name="plus" size="sm" />
              </button>
            </div>
            <label class="flex items-center gap-2 text-xs text-gray-500"
              ><input
                type="checkbox"
                :checked="allSelected"
                :disabled="busy"
                @change="toggleAll"
              />{{ t('videoWorkbench.selectAll') }}</label
            >
            <ul class="max-h-[520px] space-y-2 overflow-y-auto">
              <li
                v-for="(item, index) in project.shots"
                :key="item.id"
                class="flex items-center gap-2 rounded-xl border p-2"
                :class="
                  item.id === shotId
                    ? 'border-primary-400 bg-primary-50 dark:bg-primary-950/30'
                    : 'border-gray-100 dark:border-dark-700'
                "
              >
                <input
                  v-model="selectedShots"
                  type="checkbox"
                  :value="item.id"
                  :disabled="busy || shotPending(item.id)"
                  :aria-label="item.name"
                />
                <button
                  class="min-w-0 flex-1 text-left"
                  @click="shotId = item.id"
                >
                  <span class="block truncate text-sm font-medium">{{
                    item.name || `${t('videoWorkbench.shots')} ${index + 1}`
                  }}</span><span class="text-xs text-gray-500"
                    >{{ item.duration }}s · {{ item.resolution }} ·
                    {{
                      shotPending(item.id)
                        ? t('videoGeneration.status.processing')
                        : money(shotCost(item))
                    }}</span
                  >
                </button>
              </li>
            </ul>
          </template>
        </aside>

        <section class="workbench-panel p-5">
          <div v-if="!project" class="py-20 text-center text-sm text-gray-500">
            {{ t('videoWorkbench.createFirst') }}
          </div>
          <template v-else>
            <div class="mb-5 flex items-end gap-2">
              <label class="min-w-0 flex-1"
                ><span class="input-label">{{
                  t('videoWorkbench.projectName')
                }}</span
                ><input
                  v-model="project.name"
                  data-testid="project-name"
                  class="input"
                  maxlength="100"
                  :disabled="busy" /></label
              ><button
                class="btn btn-secondary"
                :disabled="busy"
                :aria-label="t('videoWorkbench.deleteProject')"
                @click="deleteProject"
              >
                <Icon name="trash" size="sm" />
              </button>
            </div>
            <div class="mb-5 flex items-center justify-between">
              <span
                class="text-xs"
                :class="dirty ? 'text-amber-600' : 'text-gray-500'"
                >{{
                  dirty
                    ? t('videoWorkbench.unsaved')
                    : t('videoWorkbench.saved')
                }}</span><button
                data-testid="save-project"
                class="btn btn-secondary btn-sm"
                :disabled="busy || !dirty"
                @click="saveProject"
              >
                {{ t('videoWorkbench.save') }}
              </button>
            </div>
            <form
              v-if="shot"
              class="space-y-4"
              @submit.prevent="generate([shot.id])"
            >
              <fieldset :disabled="busy" class="space-y-4 disabled:opacity-70">
                <label class="block"
                  ><span class="input-label">{{
                    t('videoGeneration.apiKey')
                  }}</span
                  ><select
                    v-model.number="keyId"
                    data-testid="video-key"
                    class="input"
                    required
                  >
                    <option :value="0" disabled>—</option>
                    <option
                      v-for="key in activeKeys"
                      :key="key.id"
                      :value="key.id"
                    >
                      {{ key.name }} · {{ key.group?.name }}
                    </option>
                  </select></label
                >
                <label class="block"
                  ><span class="input-label">{{
                    t('videoWorkbench.shotName')
                  }}</span
                  ><input v-model="shot.name" class="input" maxlength="100"
                /></label>
                <label class="block"
                  ><span class="input-label">{{
                    t('videoGeneration.prompt')
                  }}</span
                  ><textarea
                    v-model="shot.prompt"
                    data-testid="shot-prompt"
                    rows="5"
                    class="input resize-y"
                    required
                    maxlength="20000"
                    :placeholder="t('videoGeneration.promptPlaceholder')"
                  />
                </label>
                <div>
                  <span class="input-label">{{
                    t('videoWorkbench.references', {
                      count: shot.asset_ids?.length ?? 0,
                    })
                  }}</span>
                  <p class="text-xs text-gray-500">
                    {{ t('videoWorkbench.referenceHint') }}
                  </p>
                  <div class="mt-2 flex flex-wrap gap-2">
                    <button
                      v-for="id in shot.asset_ids"
                      :key="id"
                      type="button"
                      class="flex max-w-full items-center gap-2 rounded-lg border border-primary-200 px-2 py-1 text-xs text-primary-700"
                      @click="useAsset(id)"
                    >
                      <span class="truncate">{{
                        assets.find((asset) => asset.id === id)?.name || id
                      }}</span>
                      <span :aria-label="t('videoWorkbench.removeReference')"
                        >×</span
                      >
                    </button>
                  </div>
                </div>
                <label v-if="!shot.asset_ids?.length" class="block"
                  ><span class="input-label">{{
                    t('videoGeneration.referenceImage')
                  }}</span
                  ><input
                    v-model.trim="shot.image_url"
                    type="url"
                    pattern="https://.+"
                    class="input"
                    placeholder="https://"
                /></label>
                <div class="grid grid-cols-3 gap-3">
                  <label
                    ><span class="input-label">{{
                      t('videoGeneration.duration')
                    }}</span
                    ><input
                      v-model.number="shot.duration"
                      type="number"
                      min="4"
                      max="30"
                      step="1"
                      required
                      class="input"
                  /></label>
                  <label
                    ><span class="input-label">{{
                      t('videoGeneration.aspectRatio')
                    }}</span
                    ><select v-model="shot.aspect_ratio" class="input">
                      <option v-for="ratio in ratios" :key="ratio">
                        {{ ratio }}
                      </option>
                    </select></label
                  >
                  <label
                    ><span class="input-label">{{
                      t('videoGeneration.resolution')
                    }}</span
                    ><select v-model="shot.resolution" class="input">
                      <option>720p</option>
                      <option>1080p</option>
                    </select></label
                  >
                </div>
                <div class="flex flex-wrap gap-2">
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    @click="duplicateShot"
                  >
                    {{ t('videoWorkbench.duplicate') }}</button><button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    :disabled="shotIndex <= 0"
                    @click="moveShot(-1)"
                  >
                    {{ t('videoWorkbench.up') }}</button
                  ><button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    :disabled="shotIndex >= project.shots.length - 1"
                    @click="moveShot(1)"
                  >
                    {{ t('videoWorkbench.down') }}</button
                  ><button
                    type="button"
                    class="btn btn-secondary btn-sm text-red-600"
                    @click="removeShot"
                  >
                    {{ t('videoWorkbench.removeShot') }}
                  </button>
                </div>
              </fieldset>
              <div class="border-t border-gray-100 pt-4 dark:border-dark-700">
                <div class="mb-3 flex items-center justify-between">
                  <span class="text-sm text-gray-500">{{
                    t('videoWorkbench.estimate')
                  }}</span><strong
                    data-testid="shot-cost"
                    class="text-xl tabular-nums"
                    >{{ money(shotCost(shot)) }}</strong
                  >
                </div>
                <button
                  data-testid="generate-shot"
                  class="btn btn-primary w-full"
                  :disabled="
                    busy ||
                    !selectedKey ||
                    !prices ||
                    shotPending(shot.id) ||
                    !shot.prompt.trim()
                  "
                >
                  {{
                    shotPending(shot.id)
                      ? t('videoWorkbench.generating')
                      : t('videoGeneration.generate')
                  }}
                </button>
                <p class="mt-3 text-xs leading-relaxed text-gray-500">
                  {{ t('videoWorkbench.estimateHint') }}
                </p>
              </div>
            </form>
            <p v-else class="py-12 text-center text-sm text-gray-500">
              {{ t('videoWorkbench.selectShot') }}
            </p>
          </template>
        </section>

        <section class="space-y-5">
          <div class="workbench-panel overflow-hidden">
            <div class="flex items-center justify-between p-4">
              <h2 class="font-semibold">{{ t('videoGeneration.result') }}</h2>
              <a
                v-if="previewURL"
                :href="previewURL"
                :download="`muse-${previewId}.mp4`"
                class="btn btn-secondary btn-sm"
                >{{ t('videoGeneration.download') }}</a
              >
            </div>
            <div
              class="flex aspect-video items-center justify-center bg-gray-950 text-gray-300"
            >
              <video
                v-if="previewURL"
                :src="previewURL"
                controls
                playsinline
                class="h-full w-full"
              />
              <div v-else class="space-y-3 px-8 text-center text-sm">
                <Icon
                  :name="previewLoading ? 'refresh' : 'videoCamera'"
                  class="mx-auto"
                  :class="{ 'animate-spin': previewLoading }"
                  size="xl"
                />
                <p>
                  {{
                    previewLoading
                      ? t('videoGeneration.loadingVideo')
                      : t('videoGeneration.empty')
                  }}
                </p>
              </div>
            </div>
            <p v-if="previewId" class="break-all p-3 text-xs text-gray-500">
              {{ t('videoGeneration.taskId') }} {{ previewId }}
            </p>
          </div>
          <div class="workbench-panel space-y-3 p-4">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <h2 class="font-semibold">{{ t('videoWorkbench.assets') }}</h2>
              <label
                class="btn btn-secondary btn-sm cursor-pointer"
                :class="{ 'pointer-events-none opacity-50': busy }"
                >{{ t('videoWorkbench.upload')
                }}<input
                  type="file"
                  multiple
                  class="sr-only"
                  accept="image/jpeg,image/png,image/gif,image/webp"
                  :disabled="busy"
                  @change="uploadAsset"
              /></label>
            </div>
            <p class="text-xs text-gray-500">
              {{ t('videoWorkbench.uploadHint') }}
              {{
                t('videoWorkbench.assetStorage', {
                  used: (
                    assets.reduce((sum, item) => sum + item.size_bytes, 0) /
                    1048576
                  ).toFixed(1),
                })
              }}
            </p>
            <div
              class="grid max-h-64 grid-cols-3 gap-2 overflow-y-auto sm:grid-cols-4"
            >
              <div
                v-for="asset in assets"
                :key="asset.id"
                class="overflow-hidden rounded-lg border border-gray-100 dark:border-dark-700"
              >
                <button
                  class="relative block aspect-square w-full bg-gray-100 dark:bg-dark-800"
                  :class="{
                    'ring-2 ring-inset ring-primary-500':
                      shot?.asset_ids?.includes(asset.id),
                  }"
                  :aria-pressed="shot?.asset_ids?.includes(asset.id) ?? false"
                  :disabled="busy || !shot"
                  :aria-label="t('videoWorkbench.useAsset')"
                  @click="useAsset(asset.id)"
                >
                  <VideoAssetImage :id="asset.id" :name="asset.name" />
                  <span
                    v-if="shot?.asset_ids?.includes(asset.id)"
                    class="absolute right-1 top-1 rounded-full bg-primary-600 px-2 py-1 text-xs font-semibold text-white"
                    >{{ (shot.asset_ids?.indexOf(asset.id) ?? 0) + 1 }} ✓</span
                  >
                </button>
                <div class="flex items-center gap-1 px-2 py-1">
                  <span
                    class="min-w-0 flex-1 truncate text-xs"
                    :title="asset.name"
                    >{{ asset.name }}</span><button
                    :disabled="busy"
                    :aria-label="t('videoWorkbench.deleteAsset')"
                    @click="deleteAsset(asset.id)"
                  >
                    <Icon name="trash" size="xs" />
                  </button>
                </div>
              </div>
            </div>
          </div>
        </section>
      </div>

      <section v-if="project" class="workbench-panel space-y-3 p-4">
        <div class="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 class="font-semibold">{{ t('videoWorkbench.batch') }}</h2>
            <p class="mt-1 text-sm text-gray-500">
              {{
                t('videoWorkbench.selected', { count: selectedShots.length })
              }}
              · {{ t('videoWorkbench.selectedCost') }}
              <strong
                data-testid="batch-cost"
                class="text-gray-900 dark:text-white"
                >{{ money(batchCost) }}</strong
              >
            </p>
          </div>
          <button
            v-if="batchRunning"
            class="btn btn-secondary"
            @click="stopBatch = true"
          >
            {{ t('videoWorkbench.stopBatch') }}</button><button
            v-else
            data-testid="generate-batch"
            class="btn btn-primary"
            :disabled="busy || !selectedShots.length || !selectedKey || !prices"
            @click="generate(selectedShots)"
          >
            {{ t('videoWorkbench.batch') }}
          </button>
        </div>
        <p class="text-xs text-gray-500">{{ t('videoWorkbench.batchHint') }}</p>
        <p v-if="batchTotal" role="status" class="text-sm">
          {{
            t('videoWorkbench.batchProgress', {
              done: batchDone,
              total: batchTotal,
            })
          }}
        </p>
      </section>

      <section class="workbench-panel p-5">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
          <h2 class="font-semibold">{{ t('videoWorkbench.history') }}</h2>
          <select
            v-model="historyScope"
            class="input w-auto"
            @change="reloadHistory"
          >
            <option value="all">{{ t('videoWorkbench.allHistory') }}</option>
            <option v-if="project" value="project">
              {{ t('videoWorkbench.projectHistory') }}
            </option>
          </select>
        </div>
        <p class="mb-4 text-xs text-gray-500">
          {{ t('videoWorkbench.historyHint') }}
        </p>
        <div
          v-if="!history.length"
          class="py-8 text-center text-sm text-gray-500"
        >
          {{ t('videoWorkbench.noHistory') }}
        </div>
        <div class="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          <article
            v-for="item in history"
            :key="item.id"
            class="space-y-3 rounded-xl border border-gray-100 p-4 dark:border-dark-700"
          >
            <div class="flex items-start justify-between gap-2">
              <span class="line-clamp-2 text-sm font-medium">{{
                item.request.prompt || t('videoWorkbench.legacy')
              }}</span><span
                class="shrink-0 rounded-full px-2 py-1 text-xs"
                :class="
                  item.response.status === 'failed'
                    ? 'bg-red-50 text-red-700'
                    : item.response.status === 'completed'
                      ? 'bg-emerald-50 text-emerald-700'
                      : 'bg-blue-50 text-blue-700'
                "
                >{{ t(`videoGeneration.status.${item.response.status}`) }}</span
              >
            </div>
            <progress
              v-if="isPending(item)"
              :value="item.response.progress"
              max="100"
              class="h-1.5 w-full accent-primary-500"
            />
            <p v-if="item.response.error" class="text-xs text-red-600">
              {{ item.response.error }}
            </p>
            <p class="text-xs text-gray-500">
              {{ new Date(item.created_at).toLocaleString() }} ·
              {{
                item.request.duration ||
                (item.response.video?.duration_ms
                  ? Math.ceil(item.response.video.duration_ms / 1000)
                  : '—')
              }}s ·
              {{
                item.billed_cost === null
                  ? t('videoWorkbench.pendingCost')
                  : t('videoWorkbench.actualCost')
              }}
              {{
                money(
                  item.response.status === 'failed'
                    ? 0
                    : (item.billed_cost ?? item.estimated_cost),
                )
              }}
            </p>
            <div class="flex gap-2">
              <button
                v-if="item.response.status === 'completed'"
                class="btn btn-secondary btn-sm"
                :disabled="
                  previewLoading || Date.parse(item.expires_at) <= Date.now()
                "
                @click="preview(item)"
              >
                {{
                  Date.parse(item.expires_at) <= Date.now()
                    ? t('videoWorkbench.expired')
                    : t('videoWorkbench.preview')
                }}</button><button
                v-if="item.request.prompt"
                class="btn btn-secondary btn-sm"
                :disabled="busy || !project"
                @click="reuse(item)"
              >
                {{ t('videoWorkbench.reuse') }}
              </button>
            </div>
          </article>
        </div>
        <button
          v-if="hasMoreHistory"
          class="btn btn-secondary mt-4"
          :disabled="loadingHistory"
          @click="moreHistory"
        >
          {{ t('videoWorkbench.more') }}
        </button>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import VideoAssetImage from '@/components/video/VideoAssetImage.vue'
import { useVideoWorkbench } from '@/composables/useVideoWorkbench'

const {
  t,
  projects,
  project,
  projectChoice,
  shotId,
  selectedShots,
  keyId,
  assets,
  prices,
  history,
  historyScope,
  hasMoreHistory,
  loadingHistory,
  loading,
  error,
  batchRunning,
  stopBatch,
  batchDone,
  batchTotal,
  previewURL,
  previewId,
  previewLoading,
  ratios,
  shot,
  shotIndex,
  activeKeys,
  selectedKey,
  dirty,
  busy,
  batchCost,
  allSelected,
  money,
  shotCost,
  isPending,
  shotPending,
  selectProject,
  newProject,
  addShot,
  duplicateShot,
  moveShot,
  removeShot,
  toggleAll,
  saveProject,
  deleteProject,
  useAsset,
  uploadAsset,
  deleteAsset,
  reloadHistory,
  moreHistory,
  refresh,
  preview,
  reuse,
  generate,
} = useVideoWorkbench()
</script>

<style scoped>
.workbench-panel {
  @apply rounded-2xl border border-gray-200 bg-white text-gray-900 shadow-sm dark:border-dark-700 dark:bg-dark-900 dark:text-gray-100;
}
</style>
