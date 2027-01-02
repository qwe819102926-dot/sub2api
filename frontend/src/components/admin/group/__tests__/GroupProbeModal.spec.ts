import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import GroupProbeModal from '../GroupProbeModal.vue'
import { adminAPI } from '@/api/admin'
import type { AdminGroup } from '@/types'
const messages = vi.hoisted(() => ({ showSuccess: vi.fn(), showError: vi.fn() }))
vi.mock('@/stores/app', () => ({ useAppStore: () => messages }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { listProbes: vi.fn(), getModelAllowlistCandidates: vi.fn(), updateProbe: vi.fn(), listProbeResults: vi.fn(), runProbe: vi.fn() } } }))
const config = () => ({ group_id: 47, probe_type: 'candy' as const, enabled: false, interval_seconds: 1800, model_id: '', recent_results: [] })
const result = { id: 8, group_id: 47, probe_type: 'candy', status: 'success', model_id: 'gpt-4o', account_id: 16, account_name: '生图', summary: '糖果测试通过', response_text: '4', created_at: '2027-01-02T01:00:00Z', error_message: '', probability: null }
function render(extra = {}) {
 return mount(GroupProbeModal, { props: { show: true, group: { id: 47, platform: 'openai', name: 'shengtu' } as AdminGroup, ...extra }, global: { stubs: { BaseDialog: { template: '<div><slot /></div>' }, Select: { props: ['modelValue', 'options'], emits: ['update:modelValue'], template: `<select :value="modelValue" @change="$emit('update:modelValue', $event.target.value)"><option v-for="o in options" :value="o.value">{{ o.label }}</option></select>` } } } })
}
beforeEach(() => {
 vi.clearAllMocks()
 vi.mocked(adminAPI.groups.listProbes).mockResolvedValue([config()] as never)
 vi.mocked(adminAPI.groups.getModelAllowlistCandidates).mockResolvedValue(['gpt-4o', 'gpt-4o-mini'])
 vi.mocked(adminAPI.groups.updateProbe).mockImplementation(async (_id, _type, input) => ({ ...config(), ...input }) as never)
 vi.mocked(adminAPI.groups.listProbeResults).mockResolvedValue([result] as never)
 vi.mocked(adminAPI.groups.runProbe).mockResolvedValue(result as never)
})
describe('group probe configuration and history', () => {
 it('loads candidate models and persists the selection before running', async () => {
  const wrapper = render(); await flushPromises()
  expect(wrapper.findAll('option').map(o => o.text())).toEqual(['自动选择', 'gpt-4o', 'gpt-4o-mini'])
  await wrapper.find('select').setValue('gpt-4o')
  await wrapper.findAll('button').find(b => b.text() === '立即测试')!.trigger('click'); await flushPromises()
  expect(adminAPI.groups.updateProbe).toHaveBeenCalledWith(47, 'candy', { enabled: false, interval_seconds: 1800, model_id: 'gpt-4o' })
  expect(vi.mocked(adminAPI.groups.updateProbe).mock.invocationCallOrder[0]).toBeLessThan(vi.mocked(adminAPI.groups.runProbe).mock.invocationCallOrder[0])
  expect(wrapper.text()).toContain('记录 #8')
  expect(wrapper.text()).toContain('生图（#16）')
  expect(wrapper.text()).toContain('请求模型：gpt-4o')
 })
 it('opens a selected historical result from the group table', async () => {
  const wrapper = render({ initialType: 'candy', initialResultId: 8 }); await flushPromises()
  expect(adminAPI.groups.listProbeResults).toHaveBeenCalledWith(47, 'candy', 100)
  expect(wrapper.text()).toContain('记录 #8')
  expect(wrapper.find('pre').text()).toBe('4')
 })
 it('shows API error text and does not run when saving fails', async () => {
  vi.mocked(adminAPI.groups.updateProbe).mockRejectedValue({ message: '配置写入失败' })
  const wrapper = render(); await flushPromises()
  await wrapper.findAll('button').find(b => b.text() === '立即测试')!.trigger('click'); await flushPromises()
  expect(messages.showError).toHaveBeenCalledWith('配置写入失败')
  expect(adminAPI.groups.runProbe).not.toHaveBeenCalled()
 })
})
