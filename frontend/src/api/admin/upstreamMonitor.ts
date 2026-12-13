import { apiClient } from '../client'

export type UpstreamWindow = '1h' | '6h' | '24h' | '7d'

export interface UpstreamMetrics {
  requests: number
  input_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  cache_hit_rate: number | null
  output_tps: number | null
  tps_samples: number
  ttfb_p50_ms: number | null
  ttfb_p95_ms: number | null
  ttfb_samples: number
  ttft_p50_ms: number | null
  ttft_p95_ms: number | null
  ttft_samples: number
}

export interface UpstreamAccountMetrics extends UpstreamMetrics {
  account_id: number
  name: string
  platform: string
  deleted: boolean
  quota?: UpstreamQuota
}

export interface UpstreamBalance {
  source: 'wallet' | 'key_quota' | 'subscription'
  amount: number | null
  unlimited?: boolean
  currency: string
  updated_at?: string
  windows?: UpstreamQuotaWindow[]
}

export interface UpstreamQuotaWindow {
  window: '5h' | '1d' | '7d' | 'weekly' | 'monthly'
  unit?: string
  remaining?: number
  limit?: number
  remaining_percent: number
  updated_at?: string
  reset_at?: string
}

export interface UpstreamQuota {
  can_query: boolean
  balances?: UpstreamBalance[]
  windows?: UpstreamQuotaWindow[]
  local_remaining_usd?: number
}

export type UpstreamBalanceQueryState = 'ready' | 'loading' | 'failed' | 'unsupported'

export interface UpstreamReport {
  window: UpstreamWindow
  window_start: string
  as_of: string
  totals: UpstreamMetrics
  accounts: UpstreamAccountMetrics[]
}

export async function getUpstreamReport(window: UpstreamWindow, signal?: AbortSignal): Promise<UpstreamReport> {
  const { data } = await apiClient.get<UpstreamReport>('/admin/usage/upstreams', {
    params: { window },
    signal
  })
  return data
}

export async function queryUpstreamBalance(accountID: number, signal?: AbortSignal): Promise<UpstreamBalance> {
  const { data } = await apiClient.post<UpstreamBalance>(`/admin/accounts/${accountID}/upstream-remaining`, undefined, { signal })
  return data
}
