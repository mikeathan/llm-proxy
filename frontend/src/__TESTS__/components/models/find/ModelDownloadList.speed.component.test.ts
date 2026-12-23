import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ModelDownloadList from '../../../../components/models/find/ModelDownloadList.vue'
import type { ModelDownload } from '../../../../types/modelHub'

const download = (state: ModelDownload['state']): ModelDownload => ({ id: 'd1', repo: 'o/m', label: 'Q4', state, path: '/m/a.gguf', size_bytes: 10, held_bytes: 5, added_at: '' })
const list = (state: ModelDownload['state'], speed: object | null = { gentle: true, gentle_bytes_per_second: 5 * 1024 * 1024 }) =>
  mount(ModelDownloadList, { props: { downloads: [download(state)], busyIds: new Set<string>(), addedPaths: new Set<string>(), speed: speed as never } })

describe('ModelDownloadList: leaving room for other devices', () => {
  it('offers the switch with its limit while something is still to come', async () => {
    const w = list('running')
    const place = w.get('[data-test="download-speed"]')
    expect(place.text()).toContain('Up to 5 MB/s')
    await place.get('[role="switch"]').setValue(false)
    expect(w.emitted('set-gentle')).toEqual([[false]])
  })
  it('is not there once everything has arrived, or when the setting is not known', () => {
    expect(list('done').find('[data-test="download-speed"]').exists()).toBe(false)
    expect(list('running', null).find('[data-test="download-speed"]').exists()).toBe(false)
  })
})
