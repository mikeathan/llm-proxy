import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import FindingsReport from '../../../components/netaudit/FindingsReport.vue'
import { NetauditService } from '../../../services/netaudit/netauditService'
import { useNetauditViewMode } from '../../../composables/netaudit/useNetauditViewMode'
import { useProblemLayout } from '../../../composables/netaudit/useProblemLayout'
import { createAppRouter } from '../../../router'
import { toDeviceFindings, toFinding } from '../../../router/routes'
import type { FindingsReport as Report, ScanFinding } from '../../../types/netaudit'
import type { RouteLocationRaw } from 'vue-router'

// Every link to a problem must arrive at it. On 2026-12-26 none of the 29 links on the running service did: the cards start folded when
// there are more than two kinds, a folded card draws no rows, and the page said the problem was gone.
const finding = (device: string, check: string, over: Partial<ScanFinding> = {}): ScanFinding => ({
  key: `${device}|tcp|443|${check}`, device, port: 443, proto: 'tcp', check, check_title: `Title of ${check}`, severity: 'medium', evidence: `Evidence of ${check}`,
  new: false, changed: false, accepted: false, ...over,
})
const SELF = '192.0.2.60'
const FINDINGS = [
  finding('192.0.2.1', 'tls_cert_expired'),
  finding('192.0.2.1', 'web_exposure', { severity: 'info' }),
  finding('192.0.2.7', 'udp_service', { severity: 'low' }),
  finding(SELF, 'known_vulns'),
  finding('this-computer', 'host_changed_cron', { port: 0 }),
  finding('this-computer', 'host_changed_dns_settings', { port: 0 }),
  finding('domain:example.test', 'mail_spf_missing', { port: 0 }),
  finding('192.0.2.9', 'ssh_password_login', { accepted: true, accepted_note: 'known', accepted_until: '2027-03-01T00:00:00Z' }),
]
const REPORT: Report = { scanned: true, scanned_at: '2026-12-26T02:06:00Z', findings: FINDINGS, resolved: [], unscanned: [], devices_up: 4 }
const INVENTORY = {
  devices: [{ mac: 'aa:bb:cc:00:00:01', ip: '192.0.2.1', name: 'Asus router', first_seen: '', last_seen: '', approved: true, randomized: false, new: false }],
  gateway: {}, baselined: true, self: [SELF],
}

async function open(to: RouteLocationRaw) {
  const router = createAppRouter(createMemoryHistory())
  await router.push(to)
  const w = mount(FindingsReport, { props: { workspaceId: 'ws', automation: 'audit' }, global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  await flushPromises()
  return { w, router }
}

describe('a link to a problem', () => {
  beforeEach(() => {
    vi.spyOn(NetauditService, 'findings').mockResolvedValue(REPORT)
    vi.spyOn(NetauditService, 'devices').mockResolvedValue(INVENTORY as never)
    Element.prototype.scrollIntoView = vi.fn()
  })
  afterEach(() => { vi.restoreAllMocks(); document.body.innerHTML = ''; useNetauditViewMode().set('simple'); useProblemLayout().set('device') })

  for (const mode of ['simple', 'advanced'] as const) {
    for (const layout of ['device', 'check'] as const) {
      it(`opens every finding, ${mode}, laid out by ${layout}`, async () => {
        useNetauditViewMode().set(mode)
        useProblemLayout().set(layout)
        for (const f of FINDINGS) {
          const { w } = await open(toFinding(f.key))
          expect(w.findAll('[data-flash]').map((e) => e.attributes('data-key')), f.key).toEqual([f.key])
          expect(w.find('[data-test="focus-missing"]').exists(), f.key).toBe(false)
          w.unmount()
        }
      })
    }
  }

  it('shows one device only when the link names a device, and the rest again on request', async () => {
    const { w, router } = await open(toDeviceFindings('192.0.2.1'))
    expect(w.findAll('[data-test="device-card"]').map((c) => c.attributes('data-device'))).toEqual(['192.0.2.1'])
    expect(w.get('[data-test="only-device"]').text()).toContain('Asus router')
    await w.get('[data-test="show-all-devices"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.device).toBeUndefined()
    expect(w.findAll('[data-test="device-card"]').length).toBeGreaterThan(1)
  })

  it('takes the address of the computer the program runs on for "This computer", so its problems are in one place', async () => {
    const { w } = await open(toDeviceFindings(SELF))
    const cards = w.findAll('[data-test="device-card"]')
    expect(cards).toHaveLength(1)
    expect(cards[0]!.get('[data-test="device-name"]').text()).toContain('This computer')
    expect(cards[0]!.text()).toContain('Title of known_vulns')
    // The files the host watch follows are one line, not one card each.
    expect(cards[0]!.findAll('[data-test="card-toggle"]')).toHaveLength(2)
  })

  it('says so only when the problem really is not in the report', async () => {
    const { w } = await open(toFinding('192.0.2.1|tcp|1|gone'))
    expect(w.find('[data-test="focus-missing"]').exists()).toBe(true)
    // Gone, but not a dead end: the message names the device and leads to it.
    expect(w.get('[data-test="focus-missing"] [data-test="device-link"]').attributes('href')).toContain('192.0.2.1')
  })

  it('names the device on every problem, and links a known device to its row', async () => {
    const { w } = await open('/dashboard?board=network-findings')
    const router = w.findAll('[data-test="device-card"]').find((c) => c.attributes('data-device') === '192.0.2.1')!
    expect(router.get('[data-test="device-link"]').attributes('href')).toBe('/dashboard?board=network-devices&card=network-devices&host=192.0.2.1')
  })
})
