<template>
  <AppLayout>
    <div class="mx-auto max-w-screen-2xl space-y-5">
      <h1 class="text-xl font-semibold text-gray-900 dark:text-white lg:hidden">{{ t('admin.upstreamMonitor.title') }}</h1>

      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-3">
          <span id="upstream-window" class="text-sm font-medium text-gray-600 dark:text-dark-300">{{ t('admin.upstreamMonitor.window') }}</span>
          <div role="group" aria-labelledby="upstream-window" class="inline-flex gap-0.5 rounded-lg border border-gray-200 bg-white p-1 dark:border-dark-700 dark:bg-dark-800">
            <button v-for="period in windows" :key="period" type="button" :aria-pressed="period === selectedWindow"
              class="rounded-md px-2.5 py-1.5 text-xs font-semibold sm:px-3"
              :class="period === selectedWindow ? 'bg-primary-100 text-primary-800 dark:bg-primary-900/50 dark:text-primary-200' : 'text-gray-600 hover:bg-gray-50 dark:text-dark-300 dark:hover:bg-dark-700'"
              @click="selectWindow(period)">{{ t(`admin.upstreamMonitor.windows.${period}`) }}</button>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <AutoRefreshButton :enabled="enabled" :interval-seconds="intervalSeconds" :countdown="countdown" :intervals="intervals"
            @update:enabled="setEnabled" @update:interval="setInterval" />
          <button type="button" class="btn btn-secondary btn-sm gap-1.5" :disabled="loading" @click="load">
            <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />{{ t('common.refresh') }}
          </button>
        </div>
      </div>

      <div v-if="failed" role="alert" class="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-amber-50 px-4 py-3 text-sm text-amber-900 dark:bg-amber-900/30 dark:text-amber-200">
        {{ report ? t('admin.upstreamMonitor.refreshError') : t('admin.upstreamMonitor.loadError') }}
        <button type="button" class="font-semibold underline" :disabled="loading" @click="load">{{ t('admin.upstreamMonitor.retry') }}</button>
      </div>
      <div v-if="loading && !report" class="flex justify-center py-12"><LoadingSpinner /></div>

      <template v-if="report">
        <div class="grid grid-cols-2 gap-3 xl:grid-cols-5">
          <div v-for="stat in summary" :key="stat.label" class="card min-w-0 p-4 first:col-span-2 xl:first:col-span-1">
            <div class="flex items-center gap-2 text-xs font-semibold text-gray-600 dark:text-dark-300">
              <Icon :name="stat.icon" size="sm" class="shrink-0 text-primary-600 dark:text-primary-400" />{{ stat.label }}
            </div>
            <p class="my-2 break-words text-2xl font-semibold tracking-tight text-gray-900 tabular-nums dark:text-white">
              {{ stat.value }} <span v-if="stat.unit" class="text-sm font-medium text-gray-500 dark:text-dark-400">{{ stat.unit }}</span>
            </p>
            <p class="text-xs leading-5 text-gray-500 dark:text-dark-400">{{ stat.detail }}</p>
          </div>
        </div>

        <section class="card min-w-0 overflow-hidden" aria-labelledby="upstream-accounts">
          <div class="flex flex-wrap items-baseline justify-between gap-2 border-b border-gray-200 px-4 py-3 dark:border-dark-700 sm:px-5">
            <h2 id="upstream-accounts" class="font-semibold text-gray-900 dark:text-white">{{ t('admin.upstreamMonitor.accounts') }}</h2>
            <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.upstreamMonitor.period', { start: time(report.window_start), end: time(report.as_of) }) }}</p>
          </div>
          <p v-if="report.accounts.length && !report.totals.requests" role="status" class="px-4 pt-3 text-sm text-gray-600 dark:text-dark-300">{{ t('admin.upstreamMonitor.noTraffic') }}</p>
          <div class="p-3 md:p-0">
            <DataTable :columns="columns" :data="pageRows" row-key="account_id">
              <template #cell-name="{ row }">
                <div class="max-w-60 whitespace-normal break-words font-semibold">{{ row.name || t('admin.upstreamMonitor.unnamed', { id: row.account_id }) }}</div>
                <span class="detail">{{ platformDisplayName(row.platform) || t('common.unknown') }}<span v-if="row.deleted"> · {{ t('admin.upstreamMonitor.deleted') }}</span></span>
              </template>
              <template #cell-requests="{ value }"><span class="tabular-nums">{{ number(value) }}</span></template>
              <template #cell-cache_hit_rate="{ row }">
                <span class="metric" :title="row.cache_hit_rate == null ? t('admin.upstreamMonitor.noMeasurement') : undefined">{{ percent(row.cache_hit_rate) }}</span>
                <div class="detail">{{ t('admin.upstreamMonitor.cacheRead', { value: number(row.cache_read_tokens) }) }}</div>
                <div class="detail">{{ t('admin.upstreamMonitor.cacheWrite', { value: number(row.cache_write_tokens) }) }}</div>
              </template>
              <template #cell-output_tps="{ row }">
                <span class="metric">{{ row.output_tps == null ? '—' : `${number(row.output_tps)} tok/s` }}</span>
                <div class="detail">{{ t('admin.upstreamMonitor.samples', { count: number(row.tps_samples) }) }}</div>
              </template>
              <template #cell-ttfb_p95_ms="{ row }">
                <span class="metric">P95 {{ ms(row.ttfb_p95_ms) }}</span>
                <div class="detail">P50 {{ ms(row.ttfb_p50_ms) }} · {{ t('admin.upstreamMonitor.samples', { count: number(row.ttfb_samples ?? 0) }) }}</div>
              </template>
              <template #cell-ttft_p95_ms="{ row }">
                <span class="metric">P95 {{ ms(row.ttft_p95_ms) }}</span>
                <div class="detail">P50 {{ ms(row.ttft_p50_ms) }} · {{ t('admin.upstreamMonitor.samples', { count: number(row.ttft_samples) }) }}</div>
              </template>
              <template #cell-quota="{ row }">
                <UpstreamQuotaCell :quota="row.quota" :as-of="report.as_of" :queried="balanceQueries.get(row.account_id)?.balances"
                  :query-state="balanceQueries.get(row.account_id)?.state"
                  @query="checkBalance(row.account_id)" />
              </template>
              <template #empty><span class="text-sm text-gray-500 dark:text-dark-400">{{ t('admin.upstreamMonitor.noAccounts') }}</span></template>
            </DataTable>
          </div>
          <Pagination v-if="report.accounts.length > pageSize" :total="report.accounts.length" :page="page" :page-size="pageSize" :show-page-size-selector="false" @update:page="page = $event" />
        </section>

        <details class="text-xs leading-5 text-gray-600 dark:text-dark-300">
          <summary class="w-fit cursor-pointer font-medium">{{ t('admin.upstreamMonitor.definitions') }}</summary>
          <ul class="mt-2 list-disc space-y-1 pl-5">
            <li>{{ t('admin.upstreamMonitor.cacheHelp') }}</li>
            <li>{{ t('admin.upstreamMonitor.tpsHelp') }}</li>
            <li>{{ t('admin.upstreamMonitor.ttfbHelp') }}</li>
            <li>{{ t('admin.upstreamMonitor.ttftHelp') }}</li>
          </ul>
        </details>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getUpstreamReport, queryUpstreamBalance, type UpstreamBalance, type UpstreamBalanceQueryState, type UpstreamReport, type UpstreamWindow } from '@/api/admin/upstreamMonitor'
import AppLayout from '@/components/layout/AppLayout.vue'
import AutoRefreshButton from '@/components/common/AutoRefreshButton.vue'
import DataTable from '@/components/common/DataTable.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAutoRefresh } from '@/composables/useAutoRefresh'
import { useAdminComplianceStore } from '@/stores/adminCompliance'
import { useAuthStore } from '@/stores/auth'
import { platformDisplayName } from '@/constants/platformCatalog'
import { extractApiErrorCode } from '@/utils/apiError'
import UpstreamQuotaCell from './UpstreamQuotaCell.vue'

const { t, locale } = useI18n()
const auth = useAuthStore()
const compliance = useAdminComplianceStore()
const windows: UpstreamWindow[] = ['1h', '6h', '24h', '7d']
const selectedWindow = ref<UpstreamWindow>('24h')
const report = ref<UpstreamReport | null>(null)
const loading = ref(false)
const failed = ref(false)
const page = ref(1)
const pageSize = 20
let activeRequest: AbortController | undefined
type BalanceQuery = { balances: UpstreamBalance[]; state: UpstreamBalanceQueryState }
const balanceQueries = reactive(new Map<number, BalanceQuery>())
const balanceRequests = new Map<number, AbortController>()

const columns = computed(() => [
  { key: 'name', label: t('admin.upstreamMonitor.account') },
  { key: 'requests', label: t('admin.upstreamMonitor.requests') },
  { key: 'cache_hit_rate', label: t('admin.upstreamMonitor.cacheRate') },
  { key: 'output_tps', label: t('admin.upstreamMonitor.outputTps') },
  { key: 'ttfb_p95_ms', label: t('admin.upstreamMonitor.firstByte') },
  { key: 'ttft_p95_ms', label: t('admin.upstreamMonitor.firstEvent') },
  { key: 'quota', label: t('admin.upstreamMonitor.quota') }
])
const pageRows = computed(() => report.value?.accounts.slice((page.value - 1) * pageSize, page.value * pageSize) ?? [])
const decimal = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 1 }))
const rate = computed(() => new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 1 }))
const clock = computed(() => new Intl.DateTimeFormat(locale.value, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', timeZoneName: 'short' }))
const number = (value: number) => decimal.value.format(value)
const percent = (value: number | null) => value == null ? '—' : rate.value.format(value)
const ms = (value: number | null) => value == null ? '—' : `${number(value)} ms`
const time = (value: string) => clock.value.format(new Date(value))

const summary = computed(() => {
  if (!report.value) return []
  const { totals, accounts } = report.value
  const cacheRead = t('admin.upstreamMonitor.cacheRead', { value: number(totals.cache_read_tokens) })
  const cacheWrite = t('admin.upstreamMonitor.cacheWrite', { value: number(totals.cache_write_tokens) })
  const samples = (count: number) => t('admin.upstreamMonitor.samples', { count: number(count) })
  return [
    {
      icon: 'chart', label: t('admin.upstreamMonitor.requests'), value: number(totals.requests), unit: '',
      detail: t('admin.upstreamMonitor.activeAccounts', {
        active: number(accounts.filter(account => account.requests > 0).length), total: number(accounts.length)
      })
    },
    {
      icon: 'database', label: t('admin.upstreamMonitor.cacheRate'), value: percent(totals.cache_hit_rate), unit: '',
      detail: `${cacheRead} · ${cacheWrite}`
    },
    {
      icon: 'bolt', label: t('admin.upstreamMonitor.outputTps'),
      value: totals.output_tps == null ? '—' : number(totals.output_tps),
      unit: totals.output_tps == null ? '' : 'tok/s', detail: samples(totals.tps_samples)
    },
    {
      icon: 'server', label: t('admin.upstreamMonitor.ttfbP95'),
      value: totals.ttfb_p95_ms == null ? '—' : number(totals.ttfb_p95_ms),
      unit: totals.ttfb_p95_ms == null ? '' : 'ms', detail: `P50 ${ms(totals.ttfb_p50_ms)} · ${samples(totals.ttfb_samples ?? 0)}`
    },
    {
      icon: 'clock', label: t('admin.upstreamMonitor.ttftP95'),
      value: totals.ttft_p95_ms == null ? '—' : number(totals.ttft_p95_ms),
      unit: totals.ttft_p95_ms == null ? '' : 'ms', detail: `P50 ${ms(totals.ttft_p50_ms)} · ${samples(totals.ttft_samples)}`
    }
  ] as const
})

const { enabled, intervalSeconds, countdown, intervals, setEnabled, setInterval, start, resetCountdown } = useAutoRefresh({
  storageKey: 'upstream-monitor-refresh', intervals: [60, 120, 300], defaultInterval: 60,
  shouldPause: () => loading.value || document.hidden || compliance.shouldShow,
  onRefresh: load
})

function selectWindow(period: UpstreamWindow) {
  if (period === selectedWindow.value) return
  selectedWindow.value = period
  report.value = null
  page.value = 1
  void load()
}

async function load() {
  if (!auth.isAdmin || compliance.shouldShow) return
  activeRequest?.abort()
  const controller = new AbortController()
  activeRequest = controller
  failed.value = false
  loading.value = true
  resetCountdown()
  try {
    const result = await getUpstreamReport(selectedWindow.value, controller.signal)
    if (controller.signal.aborted) return
    report.value = result
    page.value = Math.min(page.value, Math.max(1, Math.ceil(result.accounts.length / pageSize)))
  } catch {
    if (!controller.signal.aborted && !compliance.shouldShow) failed.value = true
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

async function checkBalance(accountID: number) {
  if (balanceRequests.has(accountID)) return
  const controller = new AbortController()
  const previous = balanceQueries.get(accountID)?.balances ?? []
  balanceRequests.set(accountID, controller)
  balanceQueries.set(accountID, { balances: previous, state: 'loading' })
  try {
    const result = await queryUpstreamBalance(accountID, controller.signal)
    if (controller.signal.aborted) return
    const otherBalances = previous.filter(b => b.source !== result.source || b.currency !== result.currency)
    balanceQueries.set(accountID, { balances: [...otherBalances, result], state: 'ready' })
  } catch (error) {
    if (controller.signal.aborted) return
    const state = extractApiErrorCode(error) === 'UPSTREAM_REMAINING_UNSUPPORTED' ? 'unsupported' : 'failed'
    balanceQueries.set(accountID, { balances: previous, state })
  } finally {
    balanceRequests.delete(accountID)
  }
}

watch(() => compliance.shouldShow, (pending) => {
  if (!pending && compliance.status?.required === false) void load()
})

onMounted(() => {
  void load()
  if (enabled.value) start()
})
onBeforeUnmount(() => {
  activeRequest?.abort()
  balanceRequests.forEach(controller => controller.abort())
})
</script>

<style scoped>
.metric { @apply font-medium tabular-nums text-gray-900 dark:text-gray-100; }
.detail { @apply text-xs leading-5 text-gray-500 dark:text-dark-400; }
</style>
