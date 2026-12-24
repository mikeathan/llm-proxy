import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import MapViews from '../../../components/places/MapViews.vue'

const views = () => mount(MapViews, { props: { look: { view: 'transit', threeD: false } }, attachTo: document.body, global: { stubs: { Icon: true } } })

describe('MapViews', () => {
  it('opens from one button that names the view, and hands the keyboard on and back', async () => {
    const w = views()
    const opener = () => w.find('[data-test="map-views-open"]')
    expect(opener().attributes('aria-label')).toBe('Map view: Transit')
    await opener().trigger('click')
    await flushPromises()
    expect(opener().exists()).toBe(false)
    expect(document.activeElement?.textContent).toBe('Transit')
    await w.findAll('[role="radio"]').find((r) => r.text() === 'Satellite')!.trigger('click')
    await flushPromises()
    expect(w.emitted('update:look')).toEqual([[{ view: 'satellite', threeD: false }]])
    expect(document.activeElement).toBe(opener().element)
    w.unmount()
  })
})
