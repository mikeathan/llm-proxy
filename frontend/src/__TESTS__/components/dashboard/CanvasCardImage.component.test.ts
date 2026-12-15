import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import { DASHBOARD_CARD_VISIBLE } from '../../../constants/dashboard'
import { mount } from '@vue/test-utils'
import CanvasCard from '../../../components/dashboard/cards/CanvasCard.vue'

vi.mock('../../../services/automation/dispatcherService', () => ({
  DispatcherService: { readWorkspaceFile: vi.fn(), rawWorkspaceFileUrl: (ws: string, file: string) => `/files/${ws}/${file}?raw=1` },
}))

const image = { kind: 'image' as const, title: 'door.png', workspace: 'ws', path: 'snaps/door.png' }

describe('CanvasCard, image kind', () => {
  it('draws the workspace file as a picture that fits its card, and does not read it as text', () => {
    const w = mount(CanvasCard, { props: { canvas: image } })
    const img = w.get('img[data-test="canvas-image"]')
    expect(img.attributes('src')).toContain('/files/ws/snaps/door.png?raw=1')
    expect(img.attributes('alt')).toBe('door.png')
    expect(img.classes()).toContain('object-contain')
  })

  it('says so when the picture is gone', async () => {
    const w = mount(CanvasCard, { props: { canvas: image } })
    await w.get('img').trigger('error')
    expect(w.get('[role="alert"]').text()).toContain('gone')
  })

  it('reads the picture again on the way back into view only after a minute', async () => {
    vi.useFakeTimers()
    const visible = ref(true)
    const w = mount(CanvasCard, { props: { canvas: image }, global: { provide: { [DASHBOARD_CARD_VISIBLE as symbol]: visible } } })
    const first = w.get('img').attributes('src')
    visible.value = false
    await nextTick()
    vi.advanceTimersByTime(30_000)
    visible.value = true
    await nextTick()
    expect(w.get('img').attributes('src')).toBe(first)
    visible.value = false
    await nextTick()
    vi.advanceTimersByTime(31_000)
    visible.value = true
    await nextTick()
    expect(w.get('img').attributes('src')).not.toBe(first)
  })
})

afterEach(() => vi.useRealTimers())
