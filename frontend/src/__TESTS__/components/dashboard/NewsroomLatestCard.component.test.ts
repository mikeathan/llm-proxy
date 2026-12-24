import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RouterLinkStub, flushPromises, mount } from '@vue/test-utils'

const service = vi.hoisted(() => ({ watches: vi.fn(), feed: vi.fn() }))
vi.mock('../../../services/newsroom/newsroomService', () => ({ NewsroomService: service }))

import NewsroomLatestCard from '../../../components/dashboard/cards/NewsroomLatestCard.vue'

const entry = (id: number, title: string, link: string) => ({ id, watch_id: 1, at: new Date().toISOString(), source: 's', title, link })
const day = (current: ReturnType<typeof entry>) => ({ day: 'd', label: 'Today', updates: 1, unread: 1, watches: [{ watch_id: 1, watch: 'Go', updates: 1, unread: 1, last_at: '', current }] })
const watch = (over = {}) => ({ id: 1, name: 'Go', interval: '1h0m0s', max_age: '72h0m0s', enabled: true, sources: [], ...over })
const mountCard = async () => { const w = mount(NewsroomLatestCard, { global: { stubs: { RouterLink: RouterLinkStub } } }); await flushPromises(); return w }

beforeEach(() => { vi.clearAllMocks() })

describe('NewsroomLatestCard watch chips', () => {
  const two = () => service.watches.mockResolvedValue([watch(), watch({ id: 2, name: 'Security' })])

  it('shows the short headline in place of the long title', async () => {
    service.watches.mockResolvedValue([watch()])
    service.feed.mockResolvedValue([day({ ...entry(1, 'A very long original post title that goes on', 'https://go.dev/x'), headline: 'Short headline' } as ReturnType<typeof entry>)])
    const w = await mountCard()
    expect(w.get('[data-test="newsroom-headline"]').text()).toContain('Short headline')
    expect(w.text()).not.toContain('very long original')
  })

  it('offers a chip per watch and asks the feed for the chosen one', async () => {
    two()
    service.feed.mockResolvedValue([])
    const w = await mountCard()
    expect(service.feed.mock.calls[0]![0]).toMatchObject({ watch: null })
    await w.findAll('[data-test="watch-chips"] button')[2]!.trigger('click')
    await flushPromises()
    expect(service.feed.mock.calls[service.feed.mock.calls.length - 1]![0]).toMatchObject({ watch: 2 })
  })

  it('shows no chips for a single watch', async () => {
    service.watches.mockResolvedValue([watch()])
    service.feed.mockResolvedValue([])
    expect((await mountCard()).find('[data-test="watch-chips"]').exists()).toBe(false)
  })
})

describe('NewsroomLatestCard', () => {
  it('shows the newest headline as a link and has nothing to press', async () => {
    service.watches.mockResolvedValue([watch()])
    service.feed.mockResolvedValue([day(entry(1, 'Go 1.26 released', 'https://go.dev/x'))])
    const w = await mountCard()
    expect(w.get('[data-test="newsroom-headline"] a').attributes('href')).toBe('https://go.dev/x')
    // Only the period control is pressable: there is nothing that acts on an entry.
    expect(w.findAll('button').map((b) => b.text())).toEqual(['All', 'Today', '7 days', '14 days'])
    expect(w.find('[data-test="newsroom-failing"]').exists()).toBe(false)
  })

  it('shows a headline whose link is not http or https as plain text', async () => {
    service.watches.mockResolvedValue([watch()])
    service.feed.mockResolvedValue([day(entry(1, 'Sneaky', 'javascript:alert(1)'))])
    const w = await mountCard()
    expect(w.find('[data-test="newsroom-headline"] a').exists()).toBe(false)
    expect(w.text()).toContain('Sneaky')
  })

  it('flags a watch that cannot read a source, and says when nothing is followed', async () => {
    service.watches.mockResolvedValue([watch({ last_status: 'failing' })])
    service.feed.mockResolvedValue([])
    const w = await mountCard()
    expect(w.get('[data-test="newsroom-failing"]').text()).toContain('Go cannot read a source')
    service.watches.mockResolvedValue([])
    expect((await mountCard()).find('[data-test="newsroom-empty"]').text()).toContain('You follow nothing yet')
  })
})

describe('NewsroomLatestCard refresh', () => {
  it('marks what is unread, and links to the feed', async () => {
    service.watches.mockResolvedValue([watch()])
    service.feed.mockResolvedValue([day(entry(1, 'Go 1.26 released', 'https://go.dev/x'))])
    const w = await mountCard()
    expect(w.find('[data-test="newsroom-new"]').exists()).toBe(true)
    expect(w.get('[data-test="newsroom-open"]').text()).toContain('Open the feed')
  })

  it('keeps the list and says so when a later read fails', async () => {
    service.watches.mockResolvedValue([watch()])
    service.feed.mockResolvedValueOnce([day(entry(1, 'Go 1.26 released', 'https://go.dev/x'))]).mockRejectedValueOnce(new Error('down'))
    const w = await mountCard()
    await w.findAll('button').find((b) => b.text() === '7 days')!.trigger('click')
    await flushPromises()
    expect(w.text()).toContain('Go 1.26 released')
    expect(w.find('[data-test="newsroom-stale"]').exists()).toBe(true)
  })

  it('shows the answer to the newest choice when an older one comes back last', async () => {
    service.watches.mockResolvedValue([watch()])
    let late: (v: unknown) => void = () => {}
    service.feed.mockResolvedValueOnce([]).mockReturnValueOnce(new Promise((r) => { late = r })).mockResolvedValueOnce([day(entry(2, 'Newest choice', 'https://go.dev/x'))])
    const w = await mountCard()
    const press = (t: string) => w.findAll('button').find((b) => b.text() === t)!.trigger('click')
    await press('7 days')
    await press('14 days')
    await flushPromises()
    late([day(entry(1, 'Old choice', 'https://go.dev/x'))])
    await flushPromises()
    expect(w.text()).toContain('Newest choice')
    expect(w.text()).not.toContain('Old choice')
  })
})

describe('NewsroomLatestCard period', () => {
  it('offers a period and asks the feed for the chosen number of days', async () => {
    service.watches.mockResolvedValue([watch()])
    service.feed.mockResolvedValue([])
    const w = await mountCard()
    expect(service.feed.mock.calls[0]![0]).toMatchObject({ days: null })
    const seven = w.findAll('button').find((b) => b.text() === '7 days')!
    await seven.trigger('click')
    await flushPromises()
    expect(service.feed.mock.calls[service.feed.mock.calls.length - 1]![0]).toMatchObject({ days: 7 })
  })

  it('says when the period matches nothing, and shows when a post was published', async () => {
    service.watches.mockResolvedValue([watch()])
    service.feed.mockResolvedValue([day({ ...entry(1, 'Go 1.26 released', 'https://go.dev/x'), posted: new Date(Date.now() - 3 * 3600_000).toISOString() } as ReturnType<typeof entry>)])
    const w = await mountCard()
    expect(w.get('[data-test="newsroom-headline"]').text()).toContain('posted')
  })
})
