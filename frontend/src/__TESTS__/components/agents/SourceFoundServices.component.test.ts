import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import SourceFoundServices from '../../../components/agents/SourceFoundServices.vue'
import type { HttpSource } from '../../../types/panels'

const net = vi.hoisted(() => ({ devices: vi.fn(), nearby: vi.fn(), nearbyLook: vi.fn() }))
vi.mock('../../../services/netaudit/netauditService', () => ({ NetauditService: net }))

const device = (ip: string, name: string, ports: number[]) => ({ mac: `aa:${ip}`, ip, name, open_ports: ports, first_seen: '2026-12-01T00:00:00Z', last_seen: '2026-12-16T10:00:00Z', ports_scanned_at: '2026-12-16T09:00:00Z', approved: true, randomized: false, new: false })
const idle = (devices: unknown[] = [], running = false) => ({ enabled: true, running, last_look: '2026-12-16T09:30:00Z', devices })

function mountFound(sources: HttpSource[] = []) {
  return mount(SourceFoundServices, { props: { sources }, global: { stubs: { Icon: true, RouterLink: RouterLinkStub } } })
}

describe('SourceFoundServices', () => {
  beforeEach(() => {
    vi.useRealTimers()
    net.devices.mockReset(); net.nearby.mockReset(); net.nearbyLook.mockReset()
  })

  it('lists the web services found, recognised ones first, and a pick hands the service over', async () => {
    net.devices.mockResolvedValue({ devices: [device('192.168.50.20', 'Air filter', [22, 80]), device('192.168.50.21', 'hass', [8123])] })
    net.nearby.mockResolvedValue(idle())
    const w = mountFound()
    expect(w.find('[data-test="source-found-loading"]').exists()).toBe(true)
    await flushPromises()
    const items = w.findAll('[data-test="source-found-use"]')
    expect(items.map((i) => i.get('[data-test="source-found-device"]').text())).toEqual(['hass', 'Air filter'])
    expect(items[0]!.get('[data-test="source-found-kind"]').text()).toBe('Usually Home Assistant')
    expect(items[1]!.get('[data-test="source-found-kind"]').text()).toBe('Web service')
    expect(items.map((i) => i.get('[data-test="source-found-address"]').text())).toEqual(['192.168.50.21:8123', '192.168.50.20'])
    expect(items[1]!.attributes('aria-label')).toBe('Start a source from Air filter at http://192.168.50.20')
    expect(items[1]!.attributes('title')).toBe('Found by the last scan')
    expect(w.get('[data-test="source-found-count"]').text()).toBe('2')
    expect(w.get('[data-test="source-found-from"]').text()).toMatch(/^From the last scan .+ and Nearby .+\.$/)
    await items[1]!.trigger('click')
    expect(w.emitted('pick')?.[0]?.[0]).toMatchObject({ base: 'http://192.168.50.20', device: 'Air filter' })
  })

  it('shows a service already saved as a link to that source, not as a choice', async () => {
    net.devices.mockResolvedValue({ devices: [device('192.168.50.20', 'Air filter', [80])] })
    net.nearby.mockResolvedValue(idle())
    const w = mountFound([{ name: 'air', url: 'http://192.168.50.20', host: '192.168.50.20', enabled: true, auth_kind: 'none', reads: [] } as unknown as HttpSource])
    await flushPromises()
    expect(w.find('[data-test="source-found-use"]').exists()).toBe(false)
    expect(w.get('[data-test="source-found-added"]').attributes('aria-label')).toBe('Already a source: open air')
  })

  it('says how to find services when there are none, with a way to the Network page', async () => {
    net.devices.mockResolvedValue({ devices: [device('192.168.50.20', 'nas', [22])] })
    net.nearby.mockResolvedValue(idle())
    const w = mountFound()
    await flushPromises()
    expect(w.get('[data-test="source-found-empty"]').text()).toContain('No web services found yet')
    expect(w.find('[data-test="source-found-network"]').exists()).toBe(true)
  })

  it('shows nothing at all while the Network stack cannot be read', async () => {
    net.devices.mockRejectedValue(new Error('404'))
    net.nearby.mockRejectedValue(new Error('404'))
    const w = mountFound()
    await flushPromises()
    expect(w.find('[data-test="source-found"]').exists()).toBe(false)
  })

  it('Look again asks Nearby, waits for the look to end, then reads the devices again and the new service appears', async () => {
    vi.useFakeTimers()
    net.devices.mockResolvedValueOnce({ devices: [] }).mockResolvedValue({ devices: [device('192.168.50.30', 'Desk light', [80])] })
    net.nearby.mockResolvedValueOnce(idle()).mockResolvedValue(idle([{ ip: '192.168.50.30', services: ['_wled._tcp'], ports: [80], name: 'Desk light', first_heard: '', last_heard: '', known: true, new: false }]))
    net.nearbyLook.mockResolvedValue(idle([], true))
    const w = mountFound()
    await flushPromises()
    expect(w.find('[data-test="source-found-empty"]').exists()).toBe(true)
    await w.get('[data-test="source-found-look"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="source-found-look"]').text()).toBe('Looking…')
    await vi.advanceTimersByTimeAsync(1100)
    await flushPromises()
    expect(net.devices).toHaveBeenCalledTimes(2)
    expect(w.get('[data-test="source-found-use"]').text()).toContain('WLED light')
    expect(w.text()).toContain('1 web service found')
  })

  it('folds a long list to six with Show all, and past twelve a filter narrows it', async () => {
    net.devices.mockResolvedValue({ devices: Array.from({ length: 8 }, (_, i) => device(`192.168.50.${10 + i}`, `dev ${i}`, [80])) })
    net.nearby.mockResolvedValue(idle())
    const w = mountFound()
    await flushPromises()
    expect(w.findAll('[data-test="source-found-item"]')).toHaveLength(6)
    await w.get('[data-test="source-found-more"]').trigger('click')
    expect(w.findAll('[data-test="source-found-item"]')).toHaveLength(8)
    expect(w.find('[data-test="source-found-filter"]').exists()).toBe(false)
    net.devices.mockResolvedValue({ devices: Array.from({ length: 13 }, (_, i) => device(`192.168.50.${10 + i}`, `dev ${i}`, [80])) })
    const long = mountFound()
    await flushPromises()
    await long.get('[data-test="source-found-filter"]').setValue('dev 12')
    expect(long.findAll('[data-test="source-found-item"]')).toHaveLength(1)
  })
})
