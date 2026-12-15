/**
 * Admin Scheduled Tests API endpoints
 * Handles scheduled test plan management for account connectivity monitoring
 */

import { apiClient } from '../client'
import type {
  PaginatedResponse,
  ScheduledTestPlan,
  ScheduledTestResult,
  CreateScheduledTestPlanRequest,
  UpdateScheduledTestPlanRequest
} from '@/types'

/**
 * List all scheduled test plans for an account
 * @param accountId - Account ID
 * @returns List of scheduled test plans
 */
export async function listByAccount(accountId: number): Promise<ScheduledTestPlan[]> {
  const { data } = await apiClient.get<ScheduledTestPlan[]>(
    `/admin/accounts/${accountId}/scheduled-test-plans`
  )
  return data ?? []
}

/**
 * Create a new scheduled test plan
 * @param req - Plan creation request
 * @returns Created plan
 */
export async function create(req: CreateScheduledTestPlanRequest): Promise<ScheduledTestPlan> {
  const { data } = await apiClient.post<ScheduledTestPlan>(
    '/admin/scheduled-test-plans',
    req
  )
  return data
}

/**
 * Update an existing scheduled test plan
 * @param id - Plan ID
 * @param req - Fields to update
 * @returns Updated plan
 */
export async function update(id: number, req: UpdateScheduledTestPlanRequest): Promise<ScheduledTestPlan> {
  const { data } = await apiClient.put<ScheduledTestPlan>(
    `/admin/scheduled-test-plans/${id}`,
    req
  )
  return data
}

/**
 * Delete a scheduled test plan
 * @param id - Plan ID
 */
export async function deletePlan(id: number): Promise<void> {
  await apiClient.delete(`/admin/scheduled-test-plans/${id}`)
}

/**
 * List test results for a plan
 * @param planId - Plan ID
 * @param limit - Optional max number of results to return
 * @returns List of test results
 */
export async function listResults(planId: number, limit?: number, signal?: AbortSignal): Promise<ScheduledTestResult[]> {
  const { data } = await apiClient.get<ScheduledTestResult[]>(
    `/admin/scheduled-test-plans/${planId}/results`,
    {
      params: limit ? { limit } : undefined,
      signal
    }
  )
  return data ?? []
}

export type CandyPlanResult = 'correct' | 'incorrect' | 'failed' | 'running' | 'not_run'

export interface CandyPlanSummary extends ScheduledTestPlan {
  account_name: string
  result: CandyPlanResult
  tested_at?: string
}

export interface CandyPlanSettings {
  cron_expression?: string
  max_results?: number
  enabled?: boolean
}

export interface CandyPlanTarget {
  account_id: number
  model_id: string
}

export async function listCandyPlans(
  params: { page: number; page_size: number; search: string; result: string },
  signal?: AbortSignal
): Promise<PaginatedResponse<CandyPlanSummary>> {
  const { data } = await apiClient.get<PaginatedResponse<CandyPlanSummary>>(
    '/admin/scheduled-test-plans/candy', { params, signal }
  )
  return data
}

export async function createCandyPlans(settings: CandyPlanSettings, targets: CandyPlanTarget[]) {
  const { data } = await apiClient.post<{ created: number; skipped: number }>(
    '/admin/scheduled-test-plans/candy/batch', { ...settings, targets }
  )
  return data
}

export async function updateCandyPlans(settings: CandyPlanSettings, planIDs: number[]) {
  await apiClient.put('/admin/scheduled-test-plans/candy/batch', { ...settings, plan_ids: planIDs })
}

export async function runCandyPlan(id: number) {
  const { data } = await apiClient.post<{ result_id: number }>(`/admin/scheduled-test-plans/candy/${id}/run`)
  return data
}

export const scheduledTestsAPI = {
  listCandyPlans,
  createCandyPlans,
  updateCandyPlans,
  runCandyPlan,
  listByAccount,
  create,
  update,
  delete: deletePlan,
  listResults
}

export default scheduledTestsAPI
