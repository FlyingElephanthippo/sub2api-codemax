import { mount, type VueWrapper } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useOnboardingStore } from '@/stores/onboarding'
import AppLayout from '../AppLayout.vue'

const { route, compliance, drive } = vi.hoisted(() => ({
  route: { name: 'AdminDashboard' },
  compliance: { status: null as { required: boolean } | null, shouldShow: false },
  drive: vi.fn()
}))

vi.mock('vue-router', () => ({ useRoute: () => route }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/stores', () => ({ useAppStore: () => ({ sidebarCollapsed: false }) }))
vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ user: { id: 1, role: 'admin' }, isSimpleMode: false })
}))
vi.mock('@/stores/adminCompliance', () => ({ useAdminComplianceStore: () => compliance }))
vi.mock('../AppHeader.vue', () => ({ default: { template: '<header />' } }))
vi.mock('../AppSidebar.vue', () => ({ default: { template: '<aside />' } }))
vi.mock('driver.js', () => ({
  driver: ({ onDestroyed }: { onDestroyed: () => void }) => ({ drive, destroy: onDestroyed })
}))

describe('AppLayout admin onboarding', () => {
  let wrapper: VueWrapper

  beforeEach(() => {
    vi.useFakeTimers()
    drive.mockClear()
    localStorage.removeItem('admin_guide_1_admin_v4_interactive')
    route.name = 'AdminDashboard'
    compliance.status = { required: false }
    compliance.shouldShow = false
  })

  afterEach(() => {
    useOnboardingStore().getDriverInstance()?.destroy()
    wrapper.unmount()
    vi.useRealTimers()
  })

  function mountLayout() {
    wrapper = mount(AppLayout, { global: { plugins: [createPinia()] } })
  }

  it('keeps the upstream monitor visible on first visit', async () => {
    route.name = 'AdminUpstreamMonitor'
    mountLayout()
    await vi.advanceTimersByTimeAsync(2000)
    expect(drive).not.toHaveBeenCalled()
  })

  it('starts the dashboard tour after the delay when compliance is confirmed', async () => {
    mountLayout()
    await vi.advanceTimersByTimeAsync(999)
    expect(drive).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)
    expect(drive).toHaveBeenCalledTimes(1)
  })

  it.each([true, null])('skips the dashboard tour when compliance.required is %s', async required => {
    compliance.status = required === null ? null : { required }
    compliance.shouldShow = required === true
    mountLayout()
    await vi.advanceTimersByTimeAsync(2000)
    expect(drive).not.toHaveBeenCalled()
  })

  it('rechecks compliance if acknowledgement becomes required during the delay', async () => {
    mountLayout()
    await vi.advanceTimersByTimeAsync(500)
    compliance.status = { required: true }
    compliance.shouldShow = true
    await vi.advanceTimersByTimeAsync(1500)
    expect(drive).not.toHaveBeenCalled()
  })
})
