import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { keysAPI } from '@/api/keys'
import {
  createVideoTask,
  getVideoContent,
  VideoRequestError,
} from '@/api/videoGeneration'
import {
  videoWorkbenchAPI,
  type VideoProject,
  type VideoShot,
  type VideoAsset,
  type VideoHistory,
} from '@/api/videoWorkbench'
import type { ApiKey } from '@/types'

export function useVideoWorkbench() {
  const { t } = useI18n()
  const projects = ref<VideoProject[]>([])
  const project = ref<VideoProject | null>(null)
  const projectChoice = ref('')
  const saved = ref('')
  const shotId = ref('')
  const selectedShots = ref<string[]>([])
  const keys = ref<ApiKey[]>([])
  const keyId = ref(0)
  const assets = ref<VideoAsset[]>([])
  const prices = ref<Record<string, number> | null>(null)
  const history = ref<VideoHistory[]>([])
  const recentHistory = ref<VideoHistory[]>([])
  const historyScope = ref('all')
  const historyPage = ref(1)
  const hasMoreHistory = ref(false)
  const loadingHistory = ref(false)
  const loading = ref(false)
  const saving = ref(false)
  const uploading = ref(false)
  const error = ref('')
  const batchRunning = ref(false)
  const stopBatch = ref(false)
  const batchDone = ref(0)
  const batchTotal = ref(0)
  const previewURL = ref('')
  const previewId = ref('')
  const previewLoading = ref(false)
  const lifetime = new AbortController()
  const ratios = ['16:9', '9:16', '1:1', '4:3', '3:4', '21:9']
  let pollTimer: ReturnType<typeof setTimeout> | undefined
  let estimateVersion = 0
  let previewVersion = 0
  const shot = computed(() =>
    project.value?.shots.find((item) => item.id === shotId.value),
  )
  const shotIndex = computed(
    () =>
      project.value?.shots.findIndex((item) => item.id === shotId.value) ?? -1,
  )
  const activeKeys = computed(() =>
    keys.value.filter(
      (key) =>
        key.status === 'active' &&
        (!key.expires_at || Date.parse(key.expires_at) > Date.now()),
    ),
  )
  const selectedKey = computed(() =>
    activeKeys.value.find((key) => key.id === keyId.value),
  )
  const dirty = computed(
    () => !!project.value && JSON.stringify(project.value) !== saved.value,
  )
  const busy = computed(
    () =>
      loading.value || saving.value || uploading.value || batchRunning.value,
  )
  const batchCost = computed(() =>
    prices.value
      ? (project.value?.shots
          .filter((item) => selectedShots.value.includes(item.id))
          .reduce((sum, item) => sum + (shotCost(item) ?? 0), 0) ?? 0)
      : null,
  )
  const allSelected = computed(() => {
    const eligible =
      project.value?.shots.filter((item) => !shotPending(item.id)) ?? []
    return (
      eligible.length > 0 &&
      eligible.every((item) => selectedShots.value.includes(item.id))
    )
  })

  function message(err: unknown) {
    const text = (err as { message?: unknown })?.message
    return typeof text === 'string' ? text : t('videoWorkbench.network')
  }
  function money(value: number | null) {
    return value === null ? '—' : `$${value.toFixed(4)}`
  }
  function shotCost(item: VideoShot) {
    return prices.value
      ? (prices.value[item.resolution] ?? 0) * item.duration
      : null
  }
  function isPending(item: VideoHistory) {
    return ['submitting', 'queued', 'processing'].includes(item.response.status)
  }
  function shotPending(id: string) {
    return [...recentHistory.value, ...history.value].some(
      (item) => item.shot_id === id && isPending(item),
    )
  }
  function freshShot(): VideoShot {
    return {
      id: crypto.randomUUID(),
      name: `${t('videoWorkbench.shots')} ${(project.value?.shots.length ?? 0) + 1}`,
      prompt: '',
      duration: 6,
      aspect_ratio: '16:9',
      resolution: '720p',
      asset_ids: [],
      image_url: '',
    }
  }
  function discardAllowed() {
    return !dirty.value || window.confirm(t('videoWorkbench.saveBeforeLeave'))
  }
  function loadProject(item: VideoProject) {
    project.value = JSON.parse(JSON.stringify(item))
    for (const shot of project.value!.shots) {
      shot.asset_ids = [
        ...new Set([
          ...(shot.asset_ids ?? []),
          ...(shot.asset_id ? [shot.asset_id] : []),
        ]),
      ]
      delete shot.asset_id
    }
    saved.value = JSON.stringify(project.value)
    projectChoice.value = item.id
    shotId.value = item.shots[0]?.id ?? ''
    selectedShots.value = []
    if (historyScope.value === 'project') void reloadHistory()
  }
  function selectProject() {
    if (!discardAllowed()) {
      projectChoice.value = project.value?.id ?? ''
      return
    }
    const item = projects.value.find((item) => item.id === projectChoice.value)
    if (item) loadProject(item)
  }
  function newProject() {
    if (!discardAllowed()) return
    loadProject({
      id: crypto.randomUUID(),
      name: `${t('videoWorkbench.projects')} ${projects.value.length + 1}`,
      revision: 0,
      shots: [],
    })
    addShot()
  }
  function addShot() {
    if (!project.value || project.value.shots.length >= 100) return
    const item = freshShot()
    project.value.shots.push(item)
    shotId.value = item.id
  }
  function duplicateShot() {
    if (!project.value || !shot.value || project.value.shots.length >= 100)
      return
    const item = {
      ...shot.value,
      asset_ids: [...(shot.value.asset_ids ?? [])],
      id: crypto.randomUUID(),
    }
    project.value.shots.splice(shotIndex.value + 1, 0, item)
    shotId.value = item.id
  }
  function moveShot(offset: number) {
    if (!project.value) return
    const index = shotIndex.value
    const next = index + offset
    if (next < 0 || next >= project.value.shots.length) return
    const [item] = project.value.shots.splice(index, 1)
    project.value.shots.splice(next, 0, item)
  }
  function removeShot() {
    if (!project.value || !shot.value) return
    const id = shot.value.id
    project.value.shots = project.value.shots.filter((item) => item.id !== id)
    selectedShots.value = selectedShots.value.filter((value) => value !== id)
    shotId.value = project.value.shots[0]?.id ?? ''
  }
  function toggleAll() {
    selectedShots.value = allSelected.value
      ? []
      : (project.value?.shots
          .filter((item) => !shotPending(item.id))
          .map((item) => item.id) ?? [])
  }

  async function saveProject(): Promise<boolean> {
    if (!project.value || saving.value) return false
    saving.value = true
    error.value = ''
    try {
      const updated = await videoWorkbenchAPI.save(
        JSON.parse(JSON.stringify(project.value)),
      )
      project.value = updated
      saved.value = JSON.stringify(updated)
      projects.value = [
        updated,
        ...projects.value.filter((item) => item.id !== updated.id),
      ]
      return true
    } catch (err) {
      error.value = message(err)
      return false
    } finally {
      saving.value = false
    }
  }
  async function deleteProject() {
    if (!project.value || !window.confirm(t('videoWorkbench.deleteConfirm')))
      return
    try {
      const id = project.value.id
      if (project.value.revision) await videoWorkbenchAPI.deleteProject(id)
      projects.value = projects.value.filter((item) => item.id !== id)
      project.value = null
      saved.value = ''
      projectChoice.value = ''
      selectedShots.value = []
      if (projects.value[0]) loadProject(projects.value[0])
      else historyScope.value = 'all'
      await reloadHistory()
    } catch (err) {
      error.value = message(err)
    }
  }
  function useAsset(id: string) {
    if (shot.value) {
      const ids = shot.value.asset_ids ?? []
      if (ids.includes(id))
        shot.value.asset_ids = ids.filter((value) => value !== id)
      else if (ids.length < 10) shot.value.asset_ids = [...ids, id]
      else {
        error.value = t('videoWorkbench.referenceLimit')
        return
      }
      shot.value.image_url = ''
    }
  }
  async function uploadAsset(event: Event) {
    const input = event.target as HTMLInputElement
    const files = Array.from(input.files ?? [])
    input.value = ''
    if (!files.length) return
    if (
      files.some(
        (file) =>
          file.size > 5 * 1024 * 1024 ||
          !['image/jpeg', 'image/png', 'image/gif', 'image/webp'].includes(
            file.type,
          ),
      )
    ) {
      error.value = t('videoWorkbench.assetLimit')
      return
    }
    uploading.value = true
    error.value = ''
    try {
      for (const file of files) {
        const asset = await videoWorkbenchAPI.upload(file)
        assets.value.unshift(asset)
        if (shot.value && (shot.value.asset_ids?.length ?? 0) < 10)
          useAsset(asset.id)
      }
    } catch (err) {
      error.value = message(err)
    } finally {
      uploading.value = false
    }
  }
  async function deleteAsset(id: string) {
    if (!window.confirm(t('videoWorkbench.assetDeleteConfirm'))) return
    try {
      await videoWorkbenchAPI.deleteAsset(id)
      assets.value = assets.value.filter((item) => item.id !== id)
      for (const item of project.value?.shots ?? []) {
        item.asset_ids = (item.asset_ids ?? []).filter((value) => value !== id)
        if (item.asset_id === id) delete item.asset_id
      }
    } catch (err) {
      error.value = message(err)
    }
  }
  async function loadPrices() {
    const version = ++estimateVersion
    prices.value = null
    if (!selectedKey.value) return
    try {
      const result = await videoWorkbenchAPI.estimate(keyId.value)
      if (version === estimateVersion) prices.value = result
    } catch (err) {
      if (version === estimateVersion) error.value = message(err)
    }
  }
  watch(keyId, loadPrices)

  async function reloadHistory() {
    historyPage.value = 1
    await fetchHistory(false)
  }
  async function moreHistory() {
    historyPage.value++
    await fetchHistory(true)
  }
  async function fetchHistory(append: boolean) {
    loadingHistory.value = true
    try {
      const rows = await videoWorkbenchAPI.history(
        historyScope.value === 'project' ? project.value?.id : '',
        historyPage.value,
      )
      history.value = append ? [...history.value, ...rows] : rows
      hasMoreHistory.value = rows.length === 50
    } catch (err) {
      error.value = message(err)
    } finally {
      loadingHistory.value = false
    }
  }
  async function pollHistory() {
    try {
      recentHistory.value = await videoWorkbenchAPI.history()
      const lookup = new Map(recentHistory.value.map((item) => [item.id, item]))
      history.value = history.value.map((item) => lookup.get(item.id) ?? item)
      const existing = new Set(history.value.map((item) => item.id))
      const additions = recentHistory.value.filter(
        (item) =>
          !existing.has(item.id) &&
          (historyScope.value === 'all' ||
            item.project_id === project.value?.id),
      )
      history.value.unshift(...additions)
    } catch (err) {
      if (!lifetime.signal.aborted) error.value = message(err)
    }
    if (!lifetime.signal.aborted) pollTimer = setTimeout(pollHistory, 5000)
  }
  async function refresh() {
    loading.value = true
    error.value = ''
    try {
      const available: ApiKey[] = []
      for (let page = 1; ; page++) {
        const result = await keysAPI.list(page, 100, undefined, {
          signal: lifetime.signal,
        })
        available.push(
          ...result.items.filter(
            (key) => key.group?.platform === 'muse' && key.key,
          ),
        )
        if (!result.items.length || page >= result.pages) break
      }
      keys.value = available
      if (!selectedKey.value) keyId.value = activeKeys.value[0]?.id ?? 0
      const [storedProjects, storedAssets] = await Promise.all([
        videoWorkbenchAPI.projects(),
        videoWorkbenchAPI.assets(),
      ])
      projects.value = storedProjects
      assets.value = storedAssets
      if (!project.value && storedProjects[0]) loadProject(storedProjects[0])
      await Promise.all([reloadHistory(), loadPrices()])
      recentHistory.value = await videoWorkbenchAPI.history()
    } catch (err) {
      error.value = message(err)
    } finally {
      loading.value = false
    }
  }

  async function preview(item: VideoHistory) {
    const key = keys.value.find((key) => key.id === item.api_key_id)
    if (!key) {
      error.value = t('videoGeneration.keyUnavailable')
      return
    }
    const version = ++previewVersion
    previewLoading.value = true
    error.value = ''
    previewId.value = item.id
    if (previewURL.value) URL.revokeObjectURL(previewURL.value)
    previewURL.value = ''
    try {
      const blob = await getVideoContent(key.key, item.id, lifetime.signal)
      if (version === previewVersion && !lifetime.signal.aborted)
        previewURL.value = URL.createObjectURL(blob)
    } catch (err) {
      if (!lifetime.signal.aborted) error.value = message(err)
    } finally {
      if (version === previewVersion) previewLoading.value = false
    }
  }
  function reuse(item: VideoHistory) {
    if (
      !project.value ||
      !item.request.prompt ||
      project.value.shots.length >= 100
    )
      return
    const clone = { ...freshShot(), ...item.request, id: crypto.randomUUID() }
    clone.asset_ids = [
      ...new Set([
        ...(clone.asset_ids ?? []),
        ...(clone.asset_id ? [clone.asset_id] : []),
      ]),
    ].filter((id) => assets.value.some((asset) => asset.id === id))
    delete clone.asset_id
    project.value.shots.push(clone)
    shotId.value = clone.id
  }

  function pause(ms: number) {
    return new Promise<void>((resolve) => {
      const finish = () => {
        clearTimeout(timer)
        lifetime.signal.removeEventListener('abort', finish)
        resolve()
      }
      const timer = setTimeout(finish, ms)
      lifetime.signal.addEventListener('abort', finish, { once: true })
    })
  }
  async function pollOnce() {
    recentHistory.value = await videoWorkbenchAPI.history()
    history.value = await videoWorkbenchAPI.history(
      historyScope.value === 'project' ? project.value?.id : '',
    )
    historyPage.value = 1
    hasMoreHistory.value = history.value.length === 50
  }
  async function generate(ids: string[]) {
    if (busy.value || !project.value || !selectedKey.value || !prices.value)
      return
    const chosen = project.value.shots.filter(
      (item) => ids.includes(item.id) && !shotPending(item.id),
    )
    if (!chosen.length) return
    if (chosen.some((item) => !item.prompt.trim())) {
      error.value = t('videoWorkbench.incomplete')
      return
    }
    const cost = chosen.reduce((sum, item) => sum + (shotCost(item) ?? 0), 0)
    if (
      !window.confirm(
        t('videoWorkbench.batchConfirm', {
          count: chosen.length,
          cost: money(cost),
        }),
      )
    )
      return
    if (!(await saveProject())) return
    const projectId = project.value.id
    const key = selectedKey.value
    batchRunning.value = true
    stopBatch.value = false
    batchDone.value = 0
    batchTotal.value = chosen.length
    error.value = ''
    try {
      for (const item of chosen) {
        if (stopBatch.value || lifetime.signal.aborted) break
        const payload = {
          prompt: item.prompt.trim(),
          duration: item.duration,
          aspect_ratio: item.aspect_ratio,
          resolution: item.resolution,
          ...(item.asset_ids?.length
            ? { asset_ids: item.asset_ids }
            : item.image_url
              ? { image_url: item.image_url }
              : {}),
        }
        const created = await createVideoTask(
          key.key,
          payload,
          lifetime.signal,
          { projectId, shotId: item.id },
        )
        batchDone.value++
        await pollOnce()
        selectedShots.value = selectedShots.value.filter((id) => id !== item.id)
        // Sequential submission respects the upstream account's generation concurrency.
        if (batchDone.value < chosen.length) {
          let pending = ['queued', 'processing', 'submitting'].includes(
            created.status,
          )
          while (pending && !stopBatch.value && !lifetime.signal.aborted) {
            await pause(5000)
            if (stopBatch.value || lifetime.signal.aborted) break
            const rows = await videoWorkbenchAPI.history(projectId)
            const current = rows.find((row) => row.id === created.id)
            if (!current) throw new Error(t('videoWorkbench.unknown'))
            pending = isPending(current)
            recentHistory.value = rows
          }
        }
      }
    } catch (err) {
      if (!lifetime.signal.aborted)
        error.value =
          err instanceof VideoRequestError && err.status >= 500
            ? t('videoWorkbench.unknown')
            : message(err)
    } finally {
      batchRunning.value = false
      if (!lifetime.signal.aborted) {
        try {
          await pollOnce()
        } catch (err) {
          error.value = message(err)
        }
      }
    }
  }
  function beforeUnload(event: BeforeUnloadEvent) {
    if (dirty.value || batchRunning.value) {
      event.preventDefault()
      event.returnValue = ''
    }
  }
  onBeforeRouteLeave(() => {
    if (batchRunning.value && !window.confirm(t('videoWorkbench.batchHint')))
      return false
    return discardAllowed()
  })
  onMounted(async () => {
    window.addEventListener('beforeunload', beforeUnload)
    await refresh()
    if (!lifetime.signal.aborted) pollTimer = setTimeout(pollHistory, 5000)
  })
  onBeforeUnmount(() => {
    stopBatch.value = true
    lifetime.abort()
    clearTimeout(pollTimer)
    window.removeEventListener('beforeunload', beforeUnload)
    previewVersion++
    if (previewURL.value) URL.revokeObjectURL(previewURL.value)
  })
  return {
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
  }
}
