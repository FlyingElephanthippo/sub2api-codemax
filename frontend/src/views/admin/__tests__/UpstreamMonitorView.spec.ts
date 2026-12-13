import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { useAdminComplianceStore } from '@/stores/adminCompliance'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { UpstreamAccountMetrics, UpstreamMetrics, UpstreamReport } from '@/api/admin/upstreamMonitor'
import messages from '@/i18n/locales/en/admin/upstreamMonitor'
import UpstreamMonitorView from '../UpstreamMonitorView.vue'

const http = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
const auth = vi.hoisted(() => ({ isAdmin: true }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/api/client', () => ({ apiClient: http }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('vue-i18n', async () => ({
  ...(await vi.importActual<typeof import('vue-i18n')>('vue-i18n')),
  useI18n: () => ({
    locale: { value: 'en' },
    t(key: string, params: Record<string, unknown> = {}) {
      let text: unknown = { admin: messages }
      for (const part of key.split('.')) text = (text as Record<string, unknown> | undefined)?.[part]
      return String(text ?? key).replace(/\{(\w+)\}/g, (_, name: string) => String(params[name]))
    }
  })
}))

const blank: UpstreamMetrics = {
  requests: 0, input_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0, cache_hit_rate: null,
  output_tps: null, tps_samples: 0, ttfb_p50_ms: null, ttfb_p95_ms: null, ttfb_samples: 0,
  ttft_p50_ms: null, ttft_p95_ms: null, ttft_samples: 0
}
const sample: UpstreamMetrics = {
  requests: 10, input_tokens: 70, cache_read_tokens: 25, cache_write_tokens: 5, cache_hit_rate: 0.25,
  output_tps: 12.6, tps_samples: 8, ttfb_p50_ms: 0, ttfb_p95_ms: 250, ttfb_samples: 6,
  ttft_p50_ms: 15, ttft_p95_ms: 840, ttft_samples: 4
}
const account = (id: number, extra: Partial<UpstreamAccountMetrics> = {}): UpstreamAccountMetrics => ({
  ...blank, account_id: id, name: `Upstream ${id}`, platform: 'openai', deleted: false, ...extra
})
function snapshot(accounts: UpstreamAccountMetrics[] = [], totals = blank): UpstreamReport {
  return { window: '24h', window_start: '2026-12-08T03:00:00Z', as_of: '2026-12-09T03:00:00Z', accounts, totals }
}
let screen: VueWrapper
async function render() {
  screen = mount(UpstreamMonitorView)
  await flushPromises()
}
async function click(text: string) {
  const button = screen.findAll('button').find(candidate => candidate.text() === text)
  if (!button) throw new Error(`Missing button ${text}`)
  await button.trigger('click')
  await flushPromises()
}

beforeEach(() => {
  vi.resetAllMocks()
  auth.isAdmin = true
  localStorage.clear()
  setActivePinia(createPinia())
})
afterEach(() => screen.unmount())

describe('upstream monitor', () => {
  it('does not request a report when the route remounts as anonymous during logout', async () => {
    auth.isAdmin = false
    await render()
    expect(http.get).not.toHaveBeenCalled()
  })

  it('waits for administrator acknowledgement and then loads the current report once', async () => {
    const compliance = useAdminComplianceStore()
    compliance.requireAcknowledgement()
    http.get.mockResolvedValue({ data: snapshot([account(1, sample)], sample) })
    await render()
    expect(http.get).not.toHaveBeenCalled()
    http.post.mockResolvedValueOnce({ data: { ...compliance.status, required: false } })
    await compliance.accept('test')
    await flushPromises()
    expect(http.get).toHaveBeenCalledTimes(1)
    expect(screen.get('[data-row-id="1"]').text()).toContain('P95 250 ms')
  })

  it('loads the 24-hour admin endpoint and reports measured values and sample sizes', async () => {
    http.get.mockResolvedValue({ data: snapshot([account(1, sample), account(2)], sample) })
    await render()
    expect(http.get).toHaveBeenCalledWith('/admin/usage/upstreams', { params: { window: '24h' }, signal: expect.any(AbortSignal) })
    expect(http.post).not.toHaveBeenCalled()
    const measured = screen.get('[data-row-id="1"]').text()
    for (const metric of ['25%', 'Read 25 tokens', 'Wrote 5 tokens', '12.6 tok/s', '8 valid samples', 'P50 0 ms', 'P95 250 ms', '6 valid samples', 'P50 15 ms', 'P95 840 ms']) {
      expect(measured).toContain(metric)
    }
    expect(screen.get('[data-row-id="2"]').text()).toContain('P95 —')
  })

  it('paginates accounts locally, resets on a window change and handles an empty window', async () => {
    http.get.mockResolvedValueOnce({ data: snapshot(Array.from({ length: 21 }, (_, i) => account(i + 1))) })
    await render()
    expect(screen.text()).toContain('No recorded requests in this time range')
    await screen.get('button[aria-label="pagination.next"]').trigger('click')
    expect(screen.find('[data-row-id="21"]').exists()).toBe(true)
    expect(http.get).toHaveBeenCalledTimes(1)
    http.get.mockResolvedValueOnce({ data: snapshot() })
    await click('1 hour')
    expect(http.get.mock.lastCall?.[1].params).toEqual({ window: '1h' })
    expect(screen.text()).toContain('No upstream accounts found')
  })

  it('ignores an older response when it arrives after the selected window', async () => {
    let resolveOld!: (result: unknown) => void
    http.get.mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve }))
    await render()
    const signal = http.get.mock.calls[0][1].signal
    http.get.mockResolvedValueOnce({ data: snapshot([account(3)]) })
    await click('6 hours')
    expect(signal.aborted).toBe(true)
    resolveOld({ data: snapshot([account(9)]) })
    await flushPromises()
    expect(screen.find('[data-row-id="3"]').exists()).toBe(true)
    expect(screen.find('[data-row-id="9"]').exists()).toBe(false)
  })

  it('allows retry and retains the last successful snapshot on refresh errors', async () => {
    http.get.mockRejectedValueOnce(new Error('timeout'))
    await render()
    expect(screen.get('[role="alert"]').text()).toContain('Could not load')
    http.get.mockResolvedValueOnce({ data: snapshot([account(3)]) })
    await click('Retry')
    expect(screen.find('[role="alert"]').exists()).toBe(false)
    http.get.mockRejectedValueOnce(new Error('timeout'))
    await click('common.refresh')
    expect(screen.get('[role="alert"]').text()).toContain('last successful reading')
    expect(screen.find('[data-row-id="3"]').exists()).toBe(true)
    http.get.mockRejectedValueOnce(new Error('timeout'))
    await click('7 days')
    expect(screen.find('[data-row-id="3"]').exists()).toBe(false)
  })

  it('distinguishes currencies, local quota, windows and zero balance and only queries upstream on click', async () => {
    const quota = {
      can_query: true, local_remaining_usd: 50,
      balances: [{ source: 'wallet' as const, amount: 2, currency: 'CNY', updated_at: '2026-12-09T00:00:00Z' },
        { source: 'key_quota' as const, amount: 12, currency: 'USD' }],
      windows: [{ window: '5h' as const, remaining_percent: 25, reset_at: '2026-12-09T07:00:00Z' }]
    }
    http.get.mockResolvedValue({ data: snapshot([account(2, { quota }), account(3)]) })
    await render()
    expect(screen.get('[data-row-id="3"]').text()).toContain('No balance data')
    expect(http.post).not.toHaveBeenCalled()
    http.post.mockResolvedValueOnce({ data: {
      source: 'wallet', amount: 0, currency: 'CNY', updated_at: '2026-12-09T04:00:00Z',
      windows: [{ window: 'weekly', remaining_percent: 40, updated_at: '2026-12-09T04:00:00Z' }]
    } })
    await click('Check upstream balance')
    expect(http.post).toHaveBeenCalledWith('/admin/accounts/2/upstream-remaining', undefined, { signal: expect.any(AbortSignal) })
    let text = screen.get('[data-row-id="2"]').text()
    for (const value of ['0 CNY', '12 USD', '50 USD', '25%', '40%', 'Weekly quota remaining', 'Resets', 'Updated', 'Update time unknown']) expect(text).toContain(value)
    expect(text).not.toContain('2 CNY')
    http.post.mockRejectedValueOnce(new Error('provider unavailable'))
    await click('Check upstream balance')
    text = screen.get('[data-row-id="2"]').text()
    expect(text).toContain('This check failed')
    expect(text).toContain('0 CNY')
    await click('common.refresh')
    expect(screen.get('[data-row-id="2"]').text()).toContain('0 CNY')
  })

  it('separates unlimited subscriptions, unavailable amounts and negative wallet balances', async () => {
    http.get.mockResolvedValue({ data: snapshot([
      account(1, { quota: { can_query: true, balances: [{ source: 'wallet', amount: -1, currency: 'CNY' }] } }),
      account(2, { quota: { can_query: false, balances: [{ source: 'wallet', amount: null, currency: 'USD' }] } })
    ]) })
    await render()
    http.post.mockResolvedValueOnce({ data: { source: 'subscription', currency: 'USD', amount: null, unlimited: true, updated_at: '2026-12-09T03:05:00Z' } })
    await click('Check upstream balance')
    const unlimited = screen.get('[data-row-id="1"]').text()
    expect(unlimited).toContain('Unlimited')
    expect(unlimited).toContain('-1 CNY')
    expect(unlimited).not.toContain('0 USD')
    expect(unlimited).not.toContain('-1 USD')
    const missing = screen.get('[data-row-id="2"]').text()
    expect(missing).toContain('No balance data')
    expect(missing).not.toContain('0 USD')
  })

  it('marks windows as expired relative to the snapshot without expiring a later window', async () => {
    http.get.mockResolvedValue({ data: snapshot([account(1, { quota: { can_query: false, windows: [
      { window: '5h', remaining_percent: 0, reset_at: '2026-12-09T02:59:59Z' },
      { window: '7d', remaining_percent: 75, reset_at: '2026-12-09T03:00:01Z' }
    ] } })]) })
    await render()
    const row = screen.get('[data-row-id="1"]').text()
    expect(row).toContain('Previous window · expired · 0%')
    expect(row).toContain('75%')
    expect(row.match(/expired/g)).toHaveLength(1)
  })

  it('shows recorded and queried windows separately, including daily amounts and later query expiry', async () => {
    http.get.mockResolvedValue({ data: snapshot([account(1, { quota: {
      can_query: true,
      windows: [{ window: '5h', remaining_percent: 75, updated_at: '2026-12-09T02:00:00Z' }],
      balances: [{ source: 'subscription', currency: 'USD', amount: null, windows: [
        { window: 'monthly', remaining_percent: 80, updated_at: '2026-12-09T02:00:00Z' }
      ] }]
    } })]) })
    await render()
    http.post.mockResolvedValueOnce({ data: {
      source: 'key_quota', currency: 'USD', amount: null, updated_at: '2026-12-09T04:00:00Z',
      windows: [
        { window: '5h', remaining_percent: 50, unit: 'USD', remaining: 5, limit: 10,
          updated_at: '2026-12-09T04:00:00Z', reset_at: '2026-12-09T03:30:00Z' },
        { window: '1d', remaining_percent: 25, unit: 'USD', remaining: 10, limit: 40,
          updated_at: '2026-12-09T04:00:00Z', reset_at: '2026-12-10T03:30:00Z' }
      ]
    } })
    await click('Check upstream balance')
    const text = screen.get('[data-row-id="1"]').text()
    for (const value of ['Recorded upstream quota', '75%', 'Upstream subscription balance', 'Monthly quota remaining', '80%', 'Upstream key quota', 'Previous window · expired · 50%', '5 / 10 USD', '1-day quota remaining', '25%', '10 / 40 USD']) expect(text).toContain(value)
    expect(text.match(/5-hour quota remaining/g)).toHaveLength(2)
    expect(text.match(/expired/g)).toHaveLength(1)
    expect(text).not.toContain('No balance data')
  })

  it('shows key quota balance together with its rate-limit windows', async () => {
    http.get.mockResolvedValue({ data: snapshot([account(1, { quota: { can_query: true } })]) })
    await render()
    http.post.mockResolvedValueOnce({ data: {
      source: 'key_quota', currency: 'USD', amount: 23.5, updated_at: '2026-12-09T04:00:00Z',
      windows: [
        { window: '5h', unit: 'USD', remaining: 8, limit: 10, remaining_percent: 80,
          updated_at: '2026-12-09T04:00:00Z', reset_at: '2026-12-09T09:00:00Z' },
        { window: '1d', unit: 'USD', remaining: 24, limit: 40, remaining_percent: 60,
          updated_at: '2026-12-09T04:00:00Z', reset_at: '2026-12-10T04:00:00Z' }
      ]
    } })
    await click('Check upstream balance')
    const text = screen.get('[data-row-id="1"]').text()
    for (const value of ['23.5 USD', '5-hour quota remaining', '80%', '8 / 10 USD', '1-day quota remaining', '60%', '24 / 40 USD', 'Updated', 'Resets']) {
      expect(text).toContain(value)
    }
    expect(text).not.toContain('No balance data')
  })

  it('distinguishes an unsupported balance response from a query failure', async () => {
    http.get.mockResolvedValue({ data: snapshot([account(1, { quota: { can_query: true, local_remaining_usd: 5 } })]) })
    await render()
    http.post.mockRejectedValueOnce({ status: 400, code: 400, reason: 'UPSTREAM_REMAINING_UNSUPPORTED' })
    await click('Check upstream balance')
    const row = screen.get('[data-row-id="1"]')
    expect(row.get('[role="status"]').text()).toContain('does not provide a readable balance')
    expect(row.find('[role="alert"]').exists()).toBe(false)
    expect(row.text()).toContain('5 USD')
    http.post.mockRejectedValueOnce({ status: 502, code: 502, reason: 'UPSTREAM_REMAINING_UNAVAILABLE' })
    await click('Check upstream balance')
    expect(row.get('[role="alert"]').text()).toContain('This check failed')
    expect(row.find('[role="status"]').exists()).toBe(false)
  })
})
