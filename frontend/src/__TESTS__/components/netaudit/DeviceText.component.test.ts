import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import DeviceText from '../../../components/netaudit/DeviceText.vue'
import { DEVICE_DIRECTORY_INJECTION } from '../../../composables/netaudit/useDeviceNames'
import { createAppRouter } from '../../../router'
import { toDevice } from '../../../router/routes'

const show = (text: string, device: string) =>
  mount(DeviceText, {
    props: { text, device },
    global: { plugins: [createAppRouter(createMemoryHistory())], provide: { [DEVICE_DIRECTORY_INJECTION as symbol]: { refOf: (d: string) => ({ id: d, label: 'Printer', address: d, to: toDevice(d) }) } } },
  })

describe('DeviceText', () => {
  it('says the device by name in the sentence, linked to its row', () => {
    const w = show('Remote login (port 22) on 192.0.2.5 changed to 9.7', '192.0.2.5')
    expect(w.text()).toBe('Remote login (port 22) on Printer changed to 9.7')
    expect(w.get('a').attributes('href')).toContain('host=192.0.2.5')
  })

  it('leaves a sentence that does not say the device as it is', () => {
    const w = show('Something changed', '192.0.2.5')
    expect(w.text()).toBe('Something changed')
    expect(w.find('a').exists()).toBe(false)
  })
})
