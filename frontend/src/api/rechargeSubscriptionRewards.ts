import { apiClient } from './client'

export interface RechargeSubscriptionCampaign {
  id: number
  title: string
  enabled: boolean
  rules_locked?: boolean
  start_date: string
  end_date: string
  threshold: number
  currency: string
  reward_group_id: number
  reward_days: number
}
export interface RechargeSubscriptionStatus {
  campaign: RechargeSubscriptionCampaign
  total_recharged: number
  granted: boolean
  subscription_id: number | null
  granted_at: string | null
  reward_group?: {
    name: string
    daily_limit_usd?: number | null
    weekly_limit_usd?: number | null
    monthly_limit_usd?: number | null
    daily_token_limit?: number | null
    weekly_token_limit?: number | null
    monthly_token_limit?: number | null
  }
}
export interface RechargeSubscriptionParticipant {
  user_id: number
  email: string
  total_recharged: number
  granted_at: string | null
  subscription_id: number | null
}
export interface RechargeSubscriptionReport {
  campaign: RechargeSubscriptionCampaign
  total: number
  eligible_users: number
  granted_users: number
  items: RechargeSubscriptionParticipant[]
  page: number
  page_size: number
}
export const rechargeSubscriptionRewardsAPI = {
  status: () => apiClient.get<{ items: RechargeSubscriptionStatus[] }>('/payment/rewards/recharge-subscription'),
  list: () => apiClient.get<{ items: RechargeSubscriptionCampaign[] }>('/admin/payment/rewards/recharge-subscription'),
  save: (config: RechargeSubscriptionCampaign) => apiClient.put<RechargeSubscriptionCampaign>('/admin/payment/rewards/recharge-subscription', config),
  report: (id: number, page = 1) => apiClient.get<RechargeSubscriptionReport>(`/admin/payment/rewards/recharge-subscription/${id}/report`, { params: { page, page_size: 20 } })
}
