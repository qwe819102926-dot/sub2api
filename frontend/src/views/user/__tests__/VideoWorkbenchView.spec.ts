import { mount, flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import VideoWorkbenchView from '../VideoWorkbenchView.vue'
import { videoWorkbenchAPI, type VideoProject } from '@/api/videoWorkbench'
import { createVideoTask } from '@/api/videoGeneration'

vi.mock('@/components/layout/AppLayout.vue', () => ({
  default: { template: '<main><slot /></main>' },
}))
vi.mock('vue-router', () => ({ onBeforeRouteLeave: vi.fn() }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/api/keys', () => ({
  keysAPI: {
    list: vi.fn(async () => ({
      pages: 1,
      items: [
        {
          id: 8,
          key: 'test-muse-key',
          name: 'Muse',
          status: 'active',
          group: { platform: 'muse', name: 'Muse' },
        },
      ],
    })),
  },
}))
vi.mock('@/api/videoWorkbench', () => ({
  videoWorkbenchAPI: {
    projects: vi.fn(),
    assets: vi.fn(),
    assetContent: vi.fn(async () => new Blob()),
    history: vi.fn(),
    estimate: vi.fn(),
    save: vi.fn(),
  },
}))
vi.mock('@/api/videoGeneration', () => ({
  createVideoTask: vi.fn(),
  getVideoContent: vi.fn(),
  VideoRequestError: class extends Error {
    status = 500
  },
}))

const project: VideoProject = {
  id: 'a46586cb-cf37-41f9-a3bd-468a1c1550fd',
  name: 'Film',
  revision: 1,
  shots: [
    {
      id: 'f80a2346-327d-4582-bc59-f81cdf46687f',
      name: 'Opening',
      prompt: 'Original paper boat',
      duration: 6,
      aspect_ratio: '16:9',
      resolution: '720p',
    },
  ],
}

describe('Video workbench', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    vi.clearAllMocks()
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    vi.mocked(videoWorkbenchAPI.projects).mockResolvedValue([
      structuredClone(project),
    ])
    vi.mocked(videoWorkbenchAPI.assets).mockResolvedValue([])
    vi.mocked(videoWorkbenchAPI.history).mockResolvedValue([])
    vi.mocked(videoWorkbenchAPI.estimate).mockResolvedValue({
      '720p': 0.05,
      '1080p': 0.08,
    })
    vi.mocked(videoWorkbenchAPI.save).mockImplementation(async (value) => ({
      ...value,
      revision: value.revision + 1,
    }))
    vi.mocked(createVideoTask).mockResolvedValue({
      id: 'task_example',
      status: 'queued',
      progress: 0,
    })
  })
  afterEach(() => {
    vi.restoreAllMocks()
    vi.useRealTimers()
  })

  it('loads saved shots, uses server pricing and submits the project context', async () => {
    const wrapper = mount(VideoWorkbenchView, {
      global: { stubs: { RouterLink: true } },
    })
    await flushPromises()
    expect(wrapper.get('[data-testid="shot-cost"]').text()).toBe('$0.3000')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(videoWorkbenchAPI.save).toHaveBeenCalledOnce()
    expect(createVideoTask).toHaveBeenCalledWith(
      'test-muse-key',
      {
        prompt: 'Original paper boat',
        duration: 6,
        aspect_ratio: '16:9',
        resolution: '720p',
      },
      expect.anything(),
      { projectId: project.id, shotId: project.shots[0].id },
    )
    wrapper.unmount()
  })

  it('stops submission when the project save conflicts', async () => {
    vi.mocked(videoWorkbenchAPI.save).mockRejectedValue({
      message: 'Project changed in another session',
    })
    const wrapper = mount(VideoWorkbenchView, {
      global: { stubs: { RouterLink: true } },
    })
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(createVideoTask).not.toHaveBeenCalled()
    expect(wrapper.get('[role="alert"]').text()).toContain('Project changed')
    wrapper.unmount()
  })

  it('preserves legacy references and submits multiple selected assets', async () => {
    const first = '4d35992d-7507-4b69-a3de-27c1686c732b'
    const second = 'd3a1aa57-9e55-4ac5-9457-f614a576b022'
    vi.mocked(videoWorkbenchAPI.projects).mockResolvedValue([
      {
        ...structuredClone(project),
        shots: [{ ...project.shots[0], asset_id: first }],
      },
    ])
    vi.mocked(videoWorkbenchAPI.assets).mockResolvedValue(
      [first, second].map((id) => ({
        id,
        name: id,
        content_type: 'image/png',
        size_bytes: 10,
        created_at: '',
      })),
    )
    const wrapper = mount(VideoWorkbenchView, {
      global: { stubs: { RouterLink: true, VideoAssetImage: true } },
    })
    await flushPromises()
    const choices = wrapper.findAll('button[aria-pressed]')
    expect(choices[0].attributes('aria-pressed')).toBe('true')
    await choices[1].trigger('click')
    expect(choices[1].attributes('aria-pressed')).toBe('true')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(createVideoTask).toHaveBeenCalledWith(
      'test-muse-key',
      expect.objectContaining({ asset_ids: [first, second] }),
      expect.anything(),
      expect.anything(),
    )
    expect(videoWorkbenchAPI.save).toHaveBeenCalledWith(
      expect.objectContaining({
        shots: [expect.objectContaining({ asset_ids: [first, second] })],
      }),
    )
    wrapper.unmount()
  })

  it('does not submit a second shot while the first is still generating', async () => {
    const second = {
      ...project.shots[0],
      id: 'b4d8469c-3a22-4ac6-bd9c-10ce587976c1',
      name: 'Ending',
    }
    vi.mocked(videoWorkbenchAPI.projects).mockResolvedValue([
      {
        ...structuredClone(project),
        shots: [...structuredClone(project.shots), second],
      },
    ])
    vi.mocked(createVideoTask).mockImplementation(async () => {
      vi.mocked(videoWorkbenchAPI.history).mockResolvedValue([
        {
          id: 'task_example',
          api_key_id: 8,
          project_id: project.id,
          shot_id: project.shots[0].id,
          request: project.shots[0],
          response: { id: 'task_example', status: 'queued', progress: 0 },
          estimated_cost: 0.3,
          billed_cost: null,
          created_at: new Date().toISOString(),
          expires_at: '2099-01-01',
        },
      ])
      return { id: 'task_example', status: 'queued', progress: 0 }
    })
    const wrapper = mount(VideoWorkbenchView, {
      global: { stubs: { RouterLink: true } },
    })
    await flushPromises()
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await wrapper.get('[data-testid="generate-batch"]').trigger('click')
    await flushPromises()
    expect(createVideoTask).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(5000)
    expect(createVideoTask).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })
})
