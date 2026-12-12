import { beforeEach, describe, expect, it, vi } from 'vitest'
import { getHistory, redeem } from '../redeem'

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('../client', () => ({ apiClient: { get, post } }))

describe('subscription redemption choice payload', () => {
  it.each(['extend', 'reset'] as const)('sends the confirmed %s action and target subscription', async (action) => {
    post.mockResolvedValue({ data: { type: 'subscription', value: 30 } })
    await redeem('CODE', action, 7)
    expect(post).toHaveBeenLastCalledWith('/redeem', { code: 'CODE', subscription_action: action, subscription_id: 7 })
  })
})

describe('redemption history pagination', () => {
  beforeEach(() => vi.clearAllMocks())

  it.each([[undefined, undefined, 1, 20], [3, 50, 3, 50], [2, 100, 2, 100]])(
    'sends page %s and size %s to the server', async (page, size, expectedPage, expectedSize) => {
      const response = { items: [], total: 105, page: expectedPage, page_size: expectedSize, pages: 6 }
      get.mockResolvedValue({ data: response })
      expect(await getHistory(page, size)).toEqual(response)
      expect(get).toHaveBeenCalledWith('/redeem/history', {
        params: { page: expectedPage, page_size: expectedSize }
      })
    }
  )
})
