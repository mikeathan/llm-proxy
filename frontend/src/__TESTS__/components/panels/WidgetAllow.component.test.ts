import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import WidgetAllow from '../../../components/panels/WidgetAllow.vue'
import { useWidgetAllowance } from '../../../composables/panels/useWidgetAllowance'
import type { PanelDef } from '../../../types/panels'

const http = vi.hoisted(() => ({ post: vi.fn() }))
vi.mock('../../../services/httpClient', async (original) => ({ ...(await original<object>()), ...http }))

const gauge: PanelDef = { id: 'gauge', title: 'Gauge', widget: 'a1', pieces: [{ kind: 'number', title: 'CPU', tool: 'source__pc', args: { read: 'temps' } }] }
const { isAllowed, forget } = useWidgetAllowance()
const press = async (w: ReturnType<typeof mount>, name: string) => { await w.get(`[data-test="widget-allow-${name}"]`).trigger('click'); await flushPromises() }

describe('WidgetAllow', () => {
  beforeEach(() => { http.post.mockReset().mockResolvedValue({}); forget('gauge') })

  it('names the exact readings and the risk before anything is asked of the server', async () => {
    const w = mount(WidgetAllow, { props: { panel: gauge } })
    await press(w, 'open')
    expect(w.text()).toContain('source__pc')
    expect(w.text()).toContain('temps')
    expect(w.text()).toContain('could pass')
    expect(http.post).not.toHaveBeenCalled()
    expect(isAllowed(gauge)).toBe(false)
  })

  it('allows this code with these readings, and nothing that came later', async () => {
    const w = mount(WidgetAllow, { props: { panel: gauge } })
    await press(w, 'open')
    await press(w, 'confirm')
    expect(http.post).toHaveBeenCalledWith('/admin/api/widgets/allow', { id: 'gauge', widget: 'a1' })
    expect(isAllowed(gauge)).toBe(true)
    expect(isAllowed({ ...gauge, title: 'Renamed' })).toBe(true)
    expect(isAllowed({ ...gauge, widget: 'b2' })).toBe(false)
    expect(isAllowed({ ...gauge, pieces: [{ ...gauge.pieces[0]!, args: { read: 'passwords' } }] })).toBe(false)
    expect(isAllowed({ ...gauge, id: 'other' })).toBe(false)
  })

  it('stays off when the passphrase is not given, and says so', async () => {
    http.post.mockRejectedValue(new Error('no passphrase'))
    const w = mount(WidgetAllow, { props: { panel: gauge } })
    await press(w, 'open')
    await press(w, 'confirm')
    expect(isAllowed(gauge)).toBe(false)
    expect(w.get('[role="alert"]').text()).toContain('no passphrase')
  })

  it('is stopped at once, without the server', async () => {
    const w = mount(WidgetAllow, { props: { panel: gauge } })
    await press(w, 'open')
    await press(w, 'confirm')
    http.post.mockClear()
    await press(w, 'stop')
    expect(isAllowed(gauge)).toBe(false)
    expect(http.post).not.toHaveBeenCalled()
  })
})
