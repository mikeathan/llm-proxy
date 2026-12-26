import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ProblemsByDevice from '../../../components/netaudit/ProblemsByDevice.vue'
import { DEVICE_DIRECTORY_INJECTION } from '../../../composables/netaudit/useDeviceNames'
import { deviceRef } from '../../../utils/netaudit/deviceRef'
import { groupProblemsByDevice } from '../../../utils/netaudit/report'
import type { ScanFinding } from '../../../types/netaudit'

const problem = (key: string, device: string, severity: string, over: Partial<ScanFinding> = {}): ScanFinding => ({
  key, device, port: 0, check: `c-${key}`, check_title: `Title ${key}`, severity, evidence: `Evidence ${key}`, new: false, changed: false, accepted: false, ...over,
})

const show = (findings: ScanFinding[], names: Record<string, string> = {}) =>
  mount(ProblemsByDevice, {
    props: { devices: groupProblemsByDevice(findings), advanced: false },
    global: { provide: { [DEVICE_DIRECTORY_INJECTION as symbol]: { refOf: (d: string) => deviceRef(d, [], names) } } },
  })
const openAll = async (w: ReturnType<typeof show>) => { for (const t of w.findAll('[data-test="card-toggle"]')) if (t.attributes('aria-expanded') !== 'true') await t.trigger('click') }

describe('ProblemsByDevice', () => {
  const three = [problem('1', '192.0.2.1', 'low'), problem('2', '192.0.2.1', 'high'), problem('3', '192.0.2.2', 'low')]

  it('shows one card per device, those to look at before the notes, each problem by title and worst first, with its evidence one tap away', async () => {
    const w = show(three)
    expect(w.get('[data-test="needs-you"]').findAll('[data-test="device-card"]').map((c) => c.attributes('data-device'))).toEqual(['192.0.2.1'])
    expect(w.get('[data-test="notes"]').findAll('[data-test="device-card"]').map((c) => c.attributes('data-device'))).toEqual(['192.0.2.2'])
    const first = w.findAll('[data-test="device-card"]')[0]!
    expect(first.findAll('[data-test="problem-title"]').map((t) => t.text())).toEqual(['Title 2', 'Title 1'])
    expect(first.text()).not.toContain('Evidence 2')
    await openAll(w)
    expect(first.text()).toContain('Evidence 2')
  })

  it('starts open when the whole report is a problem or two, so a single problem is never behind a tap', () => {
    expect(show([problem('1', '192.0.2.1', 'low')]).text()).toContain('Evidence 1')
    expect(show(three).text()).not.toContain('Evidence 1')
  })

  it('names a device by what the person calls it, with its address, and says "This computer" for the host', () => {
    const w = show([...three, problem('h', 'this-computer', 'low')], { '192.0.2.1': 'Pixel 8' })
    expect(w.findAll('[data-test="device-name"]').map((n) => n.text().replace(/\s+/g, ' '))).toEqual(['Pixel 8192.0.2.1', '192.0.2.2', 'This computer'])
  })

  it('accepts one problem, or every problem of a device with several', async () => {
    const w = show(three)
    await openAll(w)
    const cards = w.findAll('[data-test="device-card"]')
    await cards[0]!.get('[data-key="2"]').findAll('button').find((b) => b.text() === 'This is fine')!.trigger('click')
    expect((w.emitted('accept')![0]![0] as ScanFinding).key).toBe('2')
    await cards[0]!.get('[data-test="accept-all-device"]').trigger('click')
    expect((w.emitted('accept-many')![0]![0] as ScanFinding[]).map((f) => f.key)).toEqual(['2', '1'])
    expect(cards[1]!.find('[data-test="accept-all-device"]').exists()).toBe(false)
  })

  it('does not offer to accept a problem that only a deep check has recorded', async () => {
    const w = show([problem('d', '192.0.2.9', 'low', { deep_at: '2026-11-01T00:00:00Z' })])
    await openAll(w)
    expect(w.find('[data-key="d"]').exists()).toBe(true)
    expect(w.findAll('button').some((b) => b.text() === 'This is fine')).toBe(false)
  })
})
