import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { keysAPI } from '@/api/keys'
import { createVideoTask, getVideoContent, getVideoTask } from '@/api/videoGeneration'
import VideoGenerationView from '../VideoGenerationView.vue'

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { id: 3 } }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/api/keys', () => ({ keysAPI: { list: vi.fn() } }))
vi.mock('@/api/videoGeneration', async importOriginal => ({
  ...await importOriginal<typeof import('@/api/videoGeneration')>(),
  createVideoTask: vi.fn(), getVideoTask: vi.fn(), getVideoContent: vi.fn()
}))

const storageKey = 'sub2api:muse:last-task:3'
const taskId = 'task_1234'
const museKey = { id: 8, key: 'muse-test-token', name: 'Muse key', status: 'active', group: { platform: 'muse', name: 'Muse' } }

describe('Video generation', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    window.localStorage.clear()
    vi.clearAllMocks()
    vi.mocked(keysAPI.list).mockResolvedValue({ pages: 1, items: [
      { id: 2, name: 'Other key', status: 'active', group: { platform: 'openai' } }, museKey
    ] } as Awaited<ReturnType<typeof keysAPI.list>>)
    vi.mocked(createVideoTask).mockResolvedValue({ id: taskId, status: 'queued', progress: 10 })
    vi.mocked(getVideoTask).mockResolvedValue({ id: taskId, status: 'completed', progress: 100 })
    vi.mocked(getVideoContent).mockResolvedValue(new Blob(['video'], { type: 'video/mp4' }))
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL = vi.fn(() => 'blob:muse-video')
      static revokeObjectURL = vi.fn()
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('uses the selected Muse key through creation, polling and preview', async () => {
    const wrapper = mount(VideoGenerationView, { global: { stubs: { RouterLink: true } } })
    await flushPromises()
    expect(wrapper.findAll('select').at(0)?.text()).toContain('Muse key')
    expect(wrapper.findAll('select').at(0)?.text()).not.toContain('Other key')
    await wrapper.get('textarea').setValue('A boat at sunrise')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(createVideoTask).toHaveBeenCalledWith(museKey.key, {
      prompt: 'A boat at sunrise', duration: 6, aspect_ratio: '16:9', resolution: '720p'
    }, expect.anything())
    expect(window.localStorage.getItem(storageKey)).toBe(JSON.stringify({ taskId, keyId: 8 }))
    await vi.advanceTimersByTimeAsync(4000)
    expect(getVideoTask).toHaveBeenCalledWith(museKey.key, taskId, expect.anything())
    expect(getVideoContent).toHaveBeenCalledWith(museKey.key, taskId, expect.anything())
    expect(wrapper.get('video').attributes('src')).toBe('blob:muse-video')
    expect(wrapper.get('a[download]').attributes('download')).toBe('muse-task_1234.mp4')
    wrapper.unmount()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:muse-video')
  })

  it('resumes a saved task without sending another generation request', async () => {
    window.localStorage.setItem(storageKey, JSON.stringify({ taskId, keyId: 8 }))
    const wrapper = mount(VideoGenerationView, { global: { stubs: { RouterLink: true } } })
    await flushPromises()
    expect(createVideoTask).not.toHaveBeenCalled()
    expect(getVideoTask).toHaveBeenCalledWith(museKey.key, taskId, expect.anything())
    expect(wrapper.find('video').exists()).toBe(true)
    wrapper.unmount()
  })
})
