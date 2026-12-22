/**
 * Admin Scheduled Tests API endpoints
 * Handles scheduled test plan management for account connectivity monitoring
 */

import { apiClient } from '../client'
import type {
  ScheduledTestPlan,
  ScheduledTestResult,
  CodexQualityConfig,
  CreateScheduledTestPlanRequest,
  UpdateScheduledTestPlanRequest
} from '@/types'

export interface GroupCodexPlansRequest {
  model_id: string
  cron_expression: string
  codex_config?: CodexQualityConfig
  effort?: CodexQualityConfig['effort']
  update_existing?: boolean
  preview: boolean
  confirmation?: string
}

export interface GroupCodexPlanCounts {
  eligible: number
  existing: number
  created: number
  updatable?: number
  updated?: number
  interval_updatable?: number
  effort_updatable?: number
  effort_skipped?: number
  unsupported: number
  confirmation?: string
}

export interface GroupCodexSchedule {
  model_id: string
  cron_expression: string
  plan_count: number
  candy_plan_count: number
  candy_effort?: CodexQualityConfig['effort']
}

export async function listGroupCodexSchedules(groupId: number, signal?: AbortSignal): Promise<GroupCodexSchedule[]> {
  const { data } = await apiClient.get<GroupCodexSchedule[]>(`/admin/scheduled-test-plans/groups/${groupId}/codex`, { signal })
  return data
}

export async function createGroupCodexPlans(groupId: number, request: GroupCodexPlansRequest): Promise<GroupCodexPlanCounts> {
  const { data } = await apiClient.post<GroupCodexPlanCounts>(
    `/admin/scheduled-test-plans/groups/${groupId}/codex`,
    request
  )
  return data
}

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
export async function listResults(planId: number, limit?: number, afterId?: number): Promise<ScheduledTestResult[]> {
  const { data } = await apiClient.get<ScheduledTestResult[]>(
    `/admin/scheduled-test-plans/${planId}/results`,
    {
      params: { ...(limit ? { limit } : {}), ...(afterId && afterId > 0 ? { after_id: afterId } : {}) }
    }
  )
  return data ?? []
}

export const scheduledTestsAPI = {
  listByAccount,
  create,
  createGroupCodexPlans,
  update,
  delete: deletePlan,
  listResults
}

export default scheduledTestsAPI
