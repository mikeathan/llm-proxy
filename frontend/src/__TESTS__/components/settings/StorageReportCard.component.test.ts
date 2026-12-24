import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { StorageReport } from '../../../types/storage'

const service = vi.hoisted(() => ({ storage: vi.fn() }))
const newsroom = vi.hoisted(() => ({ clearReadToday: vi.fn(), clear: vi.fn() }))
vi.mock('../../../services/admin/adminService', () => ({ AdminApiService: service }))
vi.mock('../../../services/newsroom/newsroomService', () => ({ NewsroomService: newsroom }))

import StorageReportCard from '../../../components/settings/StorageReportCard.vue'

const report = (over: Partial<StorageReport> = {}): StorageReport => ({
  root: '/data', total: 3 * 1024 * 1024, free: 40 * 1024 ** 3, size: 100 * 1024 ** 3, level: 'ok',
  rows: [
    { id: 'runs', title: 'Run history and recordings', owner: 'core', entries: ['runs'], bytes: 2 * 1024 * 1024, described: true, clean: 'Clear runtime data (Settings → Safety → Limits & reset).' },
    { id: 'stack:radio:radio.db', title: 'Radio devices and events heard nearby', owner: 'radio', entries: ['radio.db'], bytes: 1024 * 1024, described: true, cap_bytes: 64 * 1024 * 1024, records: 12 },
    { id: 'other:mystery.bin', title: 'mystery.bin', owner: '', entries: ['mystery.bin'], bytes: 10, described: false },
  ],
  workspaces: { id: 'workspaces', title: 'Workspaces', owner: 'people', entries: ['/ws'], bytes: 2048, described: true },
  ...over,
})

describe('StorageReportCard', () => {
  beforeEach(() => {
    service.storage.mockReset()
    newsroom.clearReadToday.mockReset()
    newsroom.clear.mockReset()
  })

  it('groups the stores by who keeps them, one line each, with the cap and records beside a stack file', async () => {
    service.storage.mockResolvedValue(report())
    const w = mount(StorageReportCard)
    await flushPromises()
    expect(w.get('[data-test="storage-total"]').text()).toBe('3 MB in the data folder · 40 GB free of 100 GB')
    expect(w.findAll('[data-test^="storage-group-"]').map((g) => g.attributes('data-test'))).toEqual(['storage-group-core', 'storage-group-radio', 'storage-group-people', 'storage-group-other'])
    expect(w.get('[data-test="storage-group-core"]').text()).toContain('This service')
    expect(w.get('[data-test="storage-group-radio"]').text()).toContain('Radio')
    const radio = w.get('[data-test="storage-row-stack:radio:radio.db"]')
    expect(radio.text()).toContain('at most 64 MB')
    expect(radio.text()).toContain('12 records')
    // The stack's words for the file first, its file name second.
    expect(radio.text()).toContain('Radio devices and events heard nearby')
    expect(radio.get('[data-test="item-subtitle"]').text()).toBe('radio.db')
    expect(w.get('[data-test="storage-row-runs"]').find('[data-test="item-subtitle"]').exists()).toBe(false)
    expect(w.get('[data-test="storage-group-people"]').text()).toContain('Your workspaces')
  })

  it('keeps where a store can be removed behind its (i), not as a line of its own', async () => {
    service.storage.mockResolvedValue(report())
    const w = mount(StorageReportCard)
    await flushPromises()
    const row = w.get('[data-test="storage-row-runs"]')
    expect(row.text()).not.toContain('Clear runtime data')
    await row.get('[data-test="info-tip-button"]').trigger('click')
    expect(row.get('[role="tooltip"]').text()).toContain('Clear runtime data')
    expect(w.get('[data-test="storage-row-workspaces"]').find('[data-test="storage-clean"]').exists()).toBe(false)
  })

  it('folds the files nothing describes into one quiet group that opens on a press, never hiding them', async () => {
    service.storage.mockResolvedValue(report())
    const w = mount(StorageReportCard)
    await flushPromises()
    const other = w.get('[data-test="storage-group-other"]')
    expect(other.text()).toContain('Other files (1)')
    expect(w.find('[data-test="storage-row-other:mystery.bin"]').exists()).toBe(false)
    await other.get('button').trigger('click')
    expect(w.get('[data-test="storage-row-other:mystery.bin"]').text()).toContain('mystery.bin')
    expect(w.text()).not.toContain('Not described')
  })

  it('offers to clear the Newsroom read list on its own file, asks once, and keeps everything else', async () => {
    const withNewsroom = report()
    withNewsroom.rows.push({ id: 'stack:newsroom:watches.json', title: 'watches.json', owner: 'newsroom', entries: ['watches.json'], bytes: 4096, described: true })
    service.storage.mockResolvedValue(withNewsroom)
    newsroom.clearReadToday.mockResolvedValue(143)
    const w = mount(StorageReportCard)
    await flushPromises()
    expect(w.find('[data-test="storage-row-runs"] [data-test="storage-clear-read-list"]').exists()).toBe(false)
    const row = w.get('[data-test="storage-row-stack:newsroom:watches.json"]')
    await row.get('[data-test="storage-clear-read-list"]').trigger('click')
    expect(newsroom.clearReadToday).not.toHaveBeenCalled()
    expect(row.text()).toContain('your alerts and what was already sent are kept')
    await row.get('[data-test="storage-clear-read-list-confirm"]').trigger('click')
    await flushPromises()
    expect(newsroom.clearReadToday).toHaveBeenCalledOnce()
    expect(service.storage).toHaveBeenCalledTimes(2)
    expect(w.get('[data-test="storage-clear-read-list-done"]').text()).toContain('143')
  })

  it('offers a second, separate clear for the feed, which asks first and clears every alert', async () => {
    const withNewsroom = report()
    withNewsroom.rows.push({ id: 'stack:newsroom:watches.json', title: 'watches.json', owner: 'newsroom', entries: ['watches.json'], bytes: 4096, described: true })
    service.storage.mockResolvedValue(withNewsroom)
    newsroom.clear.mockResolvedValue(7)
    const w = mount(StorageReportCard)
    await flushPromises()
    const row = w.get('[data-test="storage-row-stack:newsroom:watches.json"]')
    await row.get('[data-test="storage-clear-feed"]').trigger('click')
    expect(newsroom.clear).not.toHaveBeenCalled()
    expect(row.text()).toContain('nothing comes back as new')
    await row.get('[data-test="storage-clear-feed-confirm"]').trigger('click')
    await flushPromises()
    expect(newsroom.clear).toHaveBeenCalledWith({ scope: 'all' })
    expect(newsroom.clearReadToday).not.toHaveBeenCalled()
    expect(w.get('[data-test="storage-clear-feed-done"]').text()).toContain('7 alerts')
  })

  it('draws one bar of who keeps how much, and names every part of it', async () => {
    service.storage.mockResolvedValue(report())
    const w = mount(StorageReportCard)
    await flushPromises()
    expect(w.findAll('[data-test="share-part"]').map((p) => p.attributes('title'))).toEqual(['This service', 'Radio', 'Your workspaces', 'Other files'])
    expect(w.get('[data-test="storage-legend"]').text()).toContain('Radio1 MB')
  })

  it('shows the largest rows of a long card first, and the rest on request', async () => {
    const long = report()
    long.rows = Array.from({ length: 9 }, (_, i) => ({ id: `k${i}`, title: `Store ${i}`, owner: 'core', entries: [`k${i}`], bytes: (9 - i) * 1024, described: true }))
    service.storage.mockResolvedValue(long)
    const w = mount(StorageReportCard)
    await flushPromises()
    const rows = () => w.findAll('[data-test^="storage-row-k"]')
    expect(rows()).toHaveLength(5)
    const more = w.get('[data-test="storage-more-core"]')
    expect(more.text()).toBe('4 more · 10 KB')
    await more.trigger('click')
    expect(rows()).toHaveLength(9)
  })

  it('says when the disk is getting full', async () => {
    service.storage.mockResolvedValue(report({ level: 'critical' }))
    const w = mount(StorageReportCard)
    await flushPromises()
    expect(w.get('[data-test="storage-level"]').text()).toContain('almost full')
  })
})
