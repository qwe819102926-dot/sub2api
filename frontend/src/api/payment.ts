/**
 * User Payment API endpoints
 * Handles payment operations for regular users
 */

import { apiClient } from './client'
import type {
  PaymentConfig,
  SubscriptionPlan,
  MethodLimitsResponse,
  CheckoutInfoResponse,
  CreateOrderRequest,
  CreateOrderResult,
  PaymentOrder
} from '@/types/payment'
import type { DailyCheckinStatus, RechargeLotteryDrawResult, RechargeLotteryStatus, RewardCampaignStatus } from '@/types/payment'
import type { BasePaginationResponse } from '@/types'

export interface SubscriptionResetQuote {
  subscription_id: number
  plan_id: number
  group_id: number
  plan_name: string
  price: number
  validity_days: number
  plan_ids?: number[]
}

export type PublicOrderResult = Omit<PaymentOrder, 'user_id'>

export const paymentAPI = {
	getSubscriptionResetQuote(subscriptionId: number, planId?: number) {
		return apiClient.get<SubscriptionResetQuote>(`/payment/subscriptions/${subscriptionId}/reset-quote`, planId ? { params: { plan_id: planId } } : undefined)
	},
  /** Get payment configuration (enabled types, limits, etc.) */
  getConfig() {
    return apiClient.get<PaymentConfig>('/payment/config')
  },

  /** Get available subscription plans */
  getPlans() {
    return apiClient.get<SubscriptionPlan[]>('/payment/plans')
  },

  /** Get all checkout page data in a single call */
  getCheckoutInfo() {
    return apiClient.get<CheckoutInfoResponse>('/payment/checkout-info')
  },

  /** Get payment method limits and fee rates */
  getLimits() {
    return apiClient.get<MethodLimitsResponse>('/payment/limits')
  },

  /** Get the current user's recharge lottery chances and prize pool. */
  getRechargeLottery() {
    return apiClient.get<RechargeLotteryStatus>('/payment/lottery')
  },

  /** Draw one recharge lottery chance. */
  drawRechargeLottery() {
    return apiClient.post<RechargeLotteryDrawResult>('/payment/lottery/draw')
  },

  /** Get recharge bonuses and cumulative consumption reward progress. */
  getRewardCampaigns() {
    return apiClient.get<RewardCampaignStatus>('/payment/rewards')
  },

  /** Claim an eligible cumulative consumption reward tier. */
  claimConsumptionReward(threshold: number) {
    return apiClient.post<{ balance: number }>('/payment/rewards/consumption/claim', { threshold })
  },

  getDailyCheckin(month?: string) {
    return apiClient.get<DailyCheckinStatus>('/payment/checkin', { params: month ? { month } : undefined })
  },

  claimDailyCheckin() {
    return apiClient.post<DailyCheckinStatus>('/payment/checkin')
  },

  /** Create a new payment order */
  createOrder(data: CreateOrderRequest) {
    return apiClient.post<CreateOrderResult>('/payment/orders', data)
  },

  paySubscriptionWithWallet(planId: number, expectedPrice: number, requestId: string, subscriptionResetId?: number) {
    return apiClient.post<PaymentOrder>('/payment/subscriptions/wallet-payment', {
      plan_id: planId,
      expected_price: expectedPrice,
      ...(subscriptionResetId ? { subscription_reset_id: subscriptionResetId } : {}),
    }, { headers: { 'Idempotency-Key': requestId } })
  },

  /** Get current user's orders */
  getMyOrders(params?: { page?: number; page_size?: number; status?: string }) {
    return apiClient.get<BasePaginationResponse<PaymentOrder>>('/payment/orders/my', { params })
  },

  /** Get a specific order by ID */
  getOrder(id: number) {
    return apiClient.get<PaymentOrder>(`/payment/orders/${id}`)
  },

  /** Cancel a pending order */
  cancelOrder(id: number) {
    return apiClient.post(`/payment/orders/${id}/cancel`)
  },

  /** Verify order payment status with upstream provider */
  verifyOrder(outTradeNo: string) {
    return apiClient.post<PaymentOrder>('/payment/orders/verify', { out_trade_no: outTradeNo })
  },

  /** Resolve an order from a signed resume token without auth */
  resolveOrderPublicByResumeToken(resumeToken: string) {
    return apiClient.post<PublicOrderResult>('/payment/public/orders/resolve', { resume_token: resumeToken })
  },

  /** Request a refund for a completed order */
  requestRefund(id: number, data: { reason: string }) {
    return apiClient.post(`/payment/orders/${id}/refund-request`, data)
  },

  /** Get provider instance IDs that allow user refund */
  getRefundEligibleProviders() {
    return apiClient.get<{ provider_instance_ids: string[] }>('/payment/orders/refund-eligible-providers')
  }
}
