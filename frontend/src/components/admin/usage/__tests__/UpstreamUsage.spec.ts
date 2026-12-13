import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import UpstreamUsage from '../UpstreamUsage.vue'
import { getUpstreamAccounts } from '@/api/admin/usage'

vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))
vi.mock('@/api/admin/usage', () => ({ getUpstreamAccounts: vi.fn() }))

describe('UpstreamUsage', () => {
  it('sums accounts on the same Base URL and opens their breakdown', async () => {
    vi.mocked(getUpstreamAccounts).mockResolvedValue([
      { account_id: 1, account_name: 'Alpha', base_url: 'https://shared.example', requests: 8, total_tokens: 750_125_000, account_cost: 0.2 },
      { account_id: 2, account_name: 'Beta', base_url: 'https://shared.example', requests: 3, total_tokens: 450_000_000, account_cost: 0.1 },
      { account_id: 3, account_name: 'Gamma', base_url: 'https://other.example', requests: 2, total_tokens: 12_345, account_cost: 0.1 },
    ])
    const params = { account_id: undefined, group_id: 42, start_date: '2026-12-12', end_date: '2026-12-13' }
    const wrapper = mount(UpstreamUsage, { props: { params }, global: { stubs: { Pagination: true } } })
    await flushPromises()

    expect(getUpstreamAccounts).toHaveBeenCalledWith(params, expect.any(AbortSignal))
    const switchView = wrapper.findAll('button').find(button => button.text() === 'usage.upstreamUsage.byURL')
    expect(switchView).toBeDefined()
    expect(wrapper.findAll('tbody tr').map(row => row.findAll('td')[3].text())).toEqual(['750.1M', '450.0M', '12.3K'])

    await switchView!.trigger('click')
    const groups = wrapper.findAll('tbody tr')
    expect(groups).toHaveLength(2)
    expect(groups[0].findAll('td').map(cell => cell.text())).toEqual(['https://shared.example', '2', '11', '1.2B', '$0.3000'])

    expect(groups[0].findAll('td')[3].attributes('title')).toBe((1_200_125_000).toLocaleString())

    await groups[0].get('button').trigger('click')
    expect(wrapper.findAll('tbody tr').map(row => row.get('td').text())).toEqual(['Alpha #1', 'Beta #2'])
    wrapper.unmount()
  })
})
