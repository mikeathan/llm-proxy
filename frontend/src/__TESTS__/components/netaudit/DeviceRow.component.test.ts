import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import DeviceRow from '../../../components/netaudit/DeviceRow.vue'
import Icon from '../../../components/icons/Icon.vue'
import type { NetworkDevice } from '../../../types/netaudit'

const device = (over: Partial<NetworkDevice> = {}): NetworkDevice => ({
  mac: 'aa:bb:cc:00:00:01', ip: '192.0.2.5', name: 'Chromecast', first_seen: '2026-11-01T00:00:00Z', last_seen: new Date().toISOString(), approved: true, randomized: false, new: false, ...over,
})
const row = (d: NetworkDevice, expanded = false) => mount(DeviceRow, { props: { device: d, expanded, editing: false, draft: '', busy: false, advanced: false } })

// A device the router never hears ask for a name is a note on its row, not a finding to accept (vertex, 2026-11-09: nine of them).
describe('DeviceRow DNS note', () => {
  it('gives the note and its harmless reasons in the opened row only, for a silent device only', () => {
    expect(row(device({ dns_silent: true }), true).get('[data-test="device-dns-note"]').text()).toContain('Private DNS')
    expect(row(device(), true).find('[data-test="device-dns-note"]').exists()).toBe(false)
    const folded = row(device({ dns_silent: true }), false)
    expect(folded.find('[data-test="device-dns-note"]').exists()).toBe(false)
    expect(folded.text()).not.toContain('DNS')
  })
})

describe('DeviceRow picture and facts', () => {
  it('draws what the device probably is, and a plain device when nothing says', () => {
    const icon = (d: NetworkDevice) => row(d).get('[data-test="device-toggle"]').findComponent(Icon).props('name')
    expect(icon(device({ kind: 'printer' }))).toBe('printer')
    expect(icon(device())).toBe('device')
  })

  it('says what it looks like as a likeness, and nothing when it is not known', () => {
    expect(row(device({ kind: 'tv' }), true).get('[data-test="device-kind"]').text()).toBe('TV or streamer')
    expect(row(device(), true).find('[data-test="device-kind"]').exists()).toBe(false)
  })

  it('says a device was never scanned instead of leaving the ports out', () => {
    expect(row(device(), true).get('[data-test="device-ports"]').text()).toBe('Not scanned yet')
  })
})

describe('DeviceRow problems link', () => {
  const withProblems = async (lookup: { of: (a: string) => { count: number; severity: string } | null } | null, d = device()) => {
    const { createMemoryHistory } = await import('vue-router')
    const { createAppRouter } = await import('../../../router')
    const { DEVICE_PROBLEMS_INJECTION } = await import('../../../composables/netaudit/useDeviceProblems')
    return mount(DeviceRow, {
      props: { device: d, expanded: false, editing: false, draft: '', busy: false, advanced: false },
      global: { plugins: [createAppRouter(createMemoryHistory())], provide: lookup ? { [DEVICE_PROBLEMS_INJECTION as symbol]: lookup } : {} },
    })
  }

  it('links a device that has open problems to them, beside the row and not inside its button', async () => {
    const w = await withProblems({ of: (a) => (a === '192.0.2.5' ? { count: 2, severity: 'high' } : null) })
    const link = w.get('[data-test="device-problems"]')
    expect(link.attributes('href')).toBe('/dashboard?board=network-findings&card=network-findings&device=192.0.2.5')
    expect(link.text()).toBe('2 problems')
    expect(link.attributes('aria-label')).toContain('Show the 2 problems found on Chromecast')
    expect(w.get('[data-test="device-toggle"]').find('[data-test="device-problems"]').exists()).toBe(false)
  })

  it('says "1 problem" for one, and shows nothing for a device without problems or without a lookup', async () => {
    expect((await withProblems({ of: () => ({ count: 1, severity: 'low' }) })).get('[data-test="device-problems"]').text()).toBe('1 problem')
    expect((await withProblems({ of: () => null })).find('[data-test="device-problems"]').exists()).toBe(false)
    expect((await withProblems(null)).find('[data-test="device-problems"]').exists()).toBe(false)
  })

  it('has no link for a device that has no IPv4 address to match the audit by', async () => {
    const w = await withProblems({ of: () => ({ count: 1, severity: 'low' }) }, device({ ip: undefined }))
    expect(w.find('[data-test="device-problems"]').exists()).toBe(false)
  })
})

// What Radio heard follows "First seen" in the opened row (ADR-0061): never a new line, never on the folded row, and nothing while Radio is off.
describe('DeviceRow air phrase', () => {
  const heard = device({ air: { heard: new Date().toISOString(), ring: 'house', band: '5G', kind: 'phone' } })
  const open = (d: NetworkDevice, airState?: 'listening' | 'off', advanced = false) =>
    mount(DeviceRow, { props: { device: d, expanded: true, editing: false, draft: '', busy: false, advanced, airState } })

  it('says when and where in the opened row, on the First seen line', () => {
    const w = open(heard, 'listening')
    const phrase = w.get('[data-test="device-air"]')
    expect(phrase.text()).toContain('heard over the air')
    expect(phrase.text()).toContain('in the house')
    expect(phrase.element.closest('dd')?.previousElementSibling?.textContent).toBe('First seen')
  })

  it('keeps the band for Advanced and says nothing while Radio is off or on a folded row', () => {
    expect(open(heard, 'listening').get('[data-test="device-air"]').text()).not.toContain('GHz')
    expect(open(heard, 'listening', true).get('[data-test="device-air"]').text()).toContain('5 GHz')
    expect(open(heard, 'off').find('[data-test="device-air"]').exists()).toBe(false)
    const folded = mount(DeviceRow, { props: { device: heard, expanded: false, editing: false, draft: '', busy: false, advanced: false, airState: 'listening' } })
    expect(folded.find('[data-test="device-air"]').exists()).toBe(false)
  })

  // The "heard" words open the device's Radio page when the core gave its id; plain words when it did not, or gave one that is not an id.
  it("links the heard words to the device's Radio page", async () => {
    const { createMemoryHistory } = await import('vue-router')
    const { createAppRouter } = await import('../../../router')
    const linked = (air: NetworkDevice['air'], airLastCycle?: string) =>
      mount(DeviceRow, { props: { device: device({ air }), expanded: true, editing: false, draft: '', busy: false, advanced: false, airState: 'listening', airLastCycle }, global: { plugins: [createAppRouter(createMemoryHistory())] } })
    const at = new Date().toISOString()
    const w = linked({ heard: at, ring: 'room', page: '4ded1379' }, at)
    const link = w.get('[data-test="device-air-link"]')
    expect(link.text()).toBe("heard over the air in Radio's last listen")
    expect(link.attributes('href')).toBe('/radio/device/4ded1379')
    expect(link.attributes('aria-label')).toBe('Open Chromecast on the Radio page')
    expect(w.get('[data-test="device-air"]').text()).toContain(', near this computer')
    expect(linked({ heard: at, ring: 'room' }).find('[data-test="device-air-link"]').exists()).toBe(false)
    expect(linked({ heard: at, page: '../admin' }).find('[data-test="device-air-link"]').exists()).toBe(false)
  })
})

// A device that serves the web offers each web port as the start of an HTTP source (plan http-sources-from-the-network).
describe('DeviceRow web ports', () => {
  it('links each web port to a new source on that address, and shows nothing for a device with none', async () => {
    const { createMemoryHistory } = await import('vue-router')
    const { createAppRouter } = await import('../../../router')
    const router = createAppRouter(createMemoryHistory())
    const open = (d: NetworkDevice) => mount(DeviceRow, { props: { device: d, expanded: true, editing: false, draft: '', busy: false, advanced: false }, global: { plugins: [router] } })
    const w = open(device({ ip: '192.168.50.20', open_ports: [22, 80, 8123] }))
    const links = w.findAll('[data-test="device-use-as-source"]')
    expect(links.map((l) => l.text())).toEqual([':80→', ':8123Home Assistant→'])
    expect(links[1]!.attributes('href')).toContain('base=http://192.168.50.20:8123')
    expect(links[1]!.attributes('href')).toContain('source=new')
    expect(open(device({ ip: '192.168.50.21', open_ports: [22] })).find('[data-test="device-web-ports"]').exists()).toBe(false)
  })
})
