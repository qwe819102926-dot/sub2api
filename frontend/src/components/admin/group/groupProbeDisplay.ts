import type { GroupProbeResult } from '@/api/admin/groups'
export function statusLabel(item?: GroupProbeResult | null): string {
  if (!item) return '尚未运行'
  if (item.error_message) return '接口异常'
  if (item.status === 'success') return '通过'
  return item.probe_type === 'candy' ? '答错' : '检测失败'
}
export function colorClass(item?: GroupProbeResult | null): string {
  if (!item) return 'bg-gray-200 dark:bg-dark-600'
  if (item.error_message) return 'bg-red-500'
  return item.status === 'success' ? 'bg-emerald-500' : 'bg-amber-500'
}
export function textClass(item?: GroupProbeResult | null): string {
  if (!item) return 'text-gray-500'
  if (item.error_message) return 'text-red-600'
  return item.status === 'success' ? 'text-emerald-600' : 'text-amber-600'
}
export function historyTitle(item: GroupProbeResult): string {
  return `${new Date(item.created_at).toLocaleString()} · ${statusLabel(item)} · ${item.model_id || '—'} · ${item.account_name || '未命中账号'}${item.account_id ? `（#${item.account_id}）` : ''} · ${item.summary || item.error_message}`
}
