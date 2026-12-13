<template>
  <div class="space-y-1.5 whitespace-normal text-xs leading-5">
    <div v-for="balance in balances" :key="`${balance.source}-${balance.currency}`">
      <template v-if="balance.amount != null || balance.unlimited || !balance.windows?.length">
        {{ t(`admin.upstreamMonitor.sources.${balance.source}`) }}
        <strong v-if="balance.unlimited" class="font-semibold">{{ t('admin.upstreamMonitor.unlimited') }}</strong>
        <strong v-else-if="balance.amount != null" class="font-semibold tabular-nums">{{ amount(balance.amount) }} {{ balance.currency }}</strong>
        <span v-else>{{ t('admin.upstreamMonitor.noBalance') }}</span>
        <p class="text-gray-500 dark:text-dark-400">{{ updated(balance.updated_at) }}</p>
      </template>
    </div>
    <div v-for="(quotaWindow, index) in windows" :key="`${quotaWindow.source ?? 'recorded'}-${quotaWindow.currency ?? ''}-${quotaWindow.window}-${index}`">
      {{ quotaWindow.source ? t(`admin.upstreamMonitor.sources.${quotaWindow.source}`) : t('admin.upstreamMonitor.recordedWindow') }} · {{ t(`admin.upstreamMonitor.windowQuota.${quotaWindow.window}`) }}
      <div v-if="isExpired(quotaWindow.reset_at, quotaWindow.updated_at)" class="font-medium text-amber-700 dark:text-amber-300">
        {{ t('admin.upstreamMonitor.expiredWindow') }} · {{ amount(quotaWindow.remaining_percent) }}%
      </div>
      <strong v-else class="font-semibold tabular-nums">{{ amount(quotaWindow.remaining_percent) }}%</strong>
      <p v-if="quotaWindow.remaining != null && quotaWindow.limit != null" class="text-gray-500 dark:text-dark-400 tabular-nums">{{ amount(quotaWindow.remaining) }} / {{ amount(quotaWindow.limit) }} {{ quotaWindow.unit }}</p>
      <p class="text-gray-500 dark:text-dark-400">{{ updated(quotaWindow.updated_at) }}</p>
      <p v-if="quotaWindow.reset_at" class="text-gray-500 dark:text-dark-400">{{ t('admin.upstreamMonitor.resetsAt', { time: timestamp(quotaWindow.reset_at) }) }}</p>
    </div>
    <div v-if="quota?.local_remaining_usd != null">
      {{ t('admin.upstreamMonitor.localQuota') }} <strong class="font-semibold tabular-nums">{{ amount(quota.local_remaining_usd) }} USD</strong>
      <p class="text-gray-500 dark:text-dark-400">{{ t('admin.upstreamMonitor.observedAt', { time: timestamp(asOf) }) }}</p>
    </div>
    <span v-if="!balances.length && !windows.length && quota?.local_remaining_usd == null && queryState !== 'unsupported'" class="block text-gray-500 dark:text-dark-400">{{ t('admin.upstreamMonitor.noBalance') }}</span>
    <button v-if="quota?.can_query" type="button" :disabled="queryState === 'loading'" class="font-medium text-primary-700 underline-offset-2 hover:underline disabled:opacity-60 dark:text-primary-400" @click="$emit('query')">
      {{ queryState === 'loading' ? t('admin.upstreamMonitor.querying') : t('admin.upstreamMonitor.queryBalance') }}
    </button>
    <p v-if="queryState === 'unsupported'" role="status" class="text-gray-500 dark:text-dark-400">{{ t('admin.upstreamMonitor.queryUnsupported') }}</p>
    <p v-if="queryState === 'failed'" role="alert" class="text-amber-700 dark:text-amber-300">{{ t('admin.upstreamMonitor.queryFailed') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UpstreamBalance, UpstreamBalanceQueryState, UpstreamQuota, UpstreamQuotaWindow } from '@/api/admin/upstreamMonitor'
import { formatDateTimeToMinute } from '@/utils/format'

const props = defineProps<{
  quota?: UpstreamQuota
  asOf: string
  queried?: UpstreamBalance[]
  queryState?: UpstreamBalanceQueryState
}>()
defineEmits<{ query: [] }>()
const { t, locale } = useI18n()
const formatter = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 6 }))
const amount = (value: number) => formatter.value.format(value)
const isExpired = (resetAt?: string, observedAt?: string) => {
  if (!resetAt) return false
  const reference = Math.max(Date.parse(props.asOf), observedAt ? Date.parse(observedAt) : 0)
  return Date.parse(resetAt) <= reference
}
const timestamp = (value: string) => formatDateTimeToMinute(value, locale.value)
const updated = (value?: string) => value ? t('admin.upstreamMonitor.updatedAt', { time: timestamp(value) }) : t('admin.upstreamMonitor.updateUnknown')

const balances = computed(() => {
  const latest = new Map<string, UpstreamBalance>()
  for (const balance of [...(props.quota?.balances ?? []), ...(props.queried ?? [])]) {
    const key = `${balance.source}-${balance.currency}`
    const previous = latest.get(key)
    if (!previous?.updated_at || (balance.updated_at && Date.parse(balance.updated_at) >= Date.parse(previous.updated_at))) {
      latest.set(key, balance)
    }
  }
  return [...latest.values()]
})

const windows = computed(() => {
  const recorded: (UpstreamQuotaWindow & { source?: UpstreamBalance['source']; currency?: string })[] = props.quota?.windows ?? []
  const balanceWindows = balances.value.flatMap(balance =>
    (balance.windows ?? []).map(window => ({ ...window, source: balance.source, currency: balance.currency }))
  )
  return [...recorded, ...balanceWindows]
})
</script>
