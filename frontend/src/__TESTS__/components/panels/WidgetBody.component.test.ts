import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import WidgetBody from '../../../components/panels/WidgetBody.vue'
import { DASHBOARD_CARD_VISIBLE } from '../../../constants/dashboard'

const http = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('../../../services/httpClient', async (original) => ({ ...(await original<object>()), ...http }))

const mountBody = (widget: string, visible = ref(true)) =>
  mount(WidgetBody, { props: { widget, title: 'Calculator' }, global: { stubs: { WidgetFrame: { props: ['code'], template: '<i data-test="frame">{{ code }}</i>' } }, provide: { [DASHBOARD_CARD_VISIBLE as symbol]: visible } } })

describe('WidgetBody', () => {
  beforeEach(() => http.get.mockReset())

  it('starts when its card is first on screen, and stays when the card leaves it', async () => {
    http.get.mockResolvedValue({ id: 'a1', code: 'one' })
    const visible = ref(false)
    const w = mountBody('a1', visible)
    await flushPromises()
    expect(http.get).not.toHaveBeenCalled()
    visible.value = true
    await flushPromises()
    expect(w.get('[data-test="frame"]').text()).toBe('one')
    visible.value = false
    await flushPromises()
    expect(w.find('[data-test="frame"]').exists()).toBe(true)
  })

  it('reads the code of one id once, however many cards show it', async () => {
    http.get.mockResolvedValue({ id: 'b2', code: 'two' })
    mountBody('b2')
    mountBody('b2')
    await flushPromises()
    expect(http.get).toHaveBeenCalledTimes(1)
  })

  it('says a widget could not be read, and asks again the next time', async () => {
    http.get.mockRejectedValueOnce(new Error('no such widget')).mockResolvedValue({ id: 'c3', code: 'three' })
    const w = mountBody('c3')
    await flushPromises()
    expect(w.get('[data-test="widget-unreadable"]').text()).toContain('no such widget')
    const again = mountBody('c3')
    await flushPromises()
    expect(again.get('[data-test="frame"]').text()).toBe('three')
  })
})
