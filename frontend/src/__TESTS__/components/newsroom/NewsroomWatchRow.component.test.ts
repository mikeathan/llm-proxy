import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NewsroomWatchRow from '../../../components/newsroom/NewsroomWatchRow.vue'
import type { NewsroomWatch } from '../../../types/newsroom'

const watch = (over: Partial<NewsroomWatch>): NewsroomWatch => ({ id: 1, name: 'AI news', interval: '1h0m0s', max_age: '72h0m0s', enabled: true, sources: [], ...over })

describe('NewsroomWatchRow', () => {
  it('names each source the last check could not read, even when the check itself found nothing new', () => {
    const w = mount(NewsroomWatchRow, { props: { busy: false, watch: watch({ last_status: 'nothing_new', last_problems: ['telegram X: this channel has no public preview, so it cannot be watched'] }) } })
    const warning = w.get('[data-test="watch-problems"]')
    expect(warning.text()).toContain('telegram X: this channel has no public preview')
    expect(warning.attributes('role')).toBe('status')
  })

  it('shows no warning block when every source was read', () => {
    const w = mount(NewsroomWatchRow, { props: { busy: false, watch: watch({ last_status: 'nothing_new' }) } })
    expect(w.find('[data-test="watch-problems"]').exists()).toBe(false)
  })

  it('says nothing about coverage when the last check read every source and held nothing back', () => {
    const w = mount(NewsroomWatchRow, { props: { busy: false, watch: watch({ last_status: 'nothing_new', last_coverage: { sources: 3, read: 3 } }) } })
    expect(w.find('[data-test="watch-coverage"]').exists()).toBe(false)
  })

  it('says what the last check left unread, dropped or held for the next one', () => {
    const w = mount(NewsroomWatchRow, {
      props: { busy: false, watch: watch({ last_status: 'nothing_new', last_coverage: { sources: 9, read: 6, waiting: 3, no_text: 12, held: 4 } }) },
    })
    const text = w.get('[data-test="watch-coverage"]').text()
    expect(text).toContain('3 sources were read too recently')
    expect(text).toContain('12 posts with no text')
    expect(text).toContain('4 more new posts wait for the next check')
  })

  it('uses the singular for one post', () => {
    const w = mount(NewsroomWatchRow, { props: { busy: false, watch: watch({ last_coverage: { sources: 1, read: 1, no_text: 1, held: 1 } }) } })
    const text = w.get('[data-test="watch-coverage"]').text()
    expect(text).toContain('1 post with no text')
    expect(text).toContain('1 more new post waits')
  })
})

describe('NewsroomWatchRow actions', () => {
  it('keeps Check now and Edit in the row and Delete behind one ⋯, which only says it was picked', async () => {
    const w = mount(NewsroomWatchRow, { props: { busy: false, watch: watch({}) }, attachTo: document.body, global: { stubs: { Icon: true } } })
    const names = w.findAll('button').map((b) => b.text())
    expect(names).toContain('Edit')
    expect(names).not.toContain('Delete')
    expect(w.get('[data-test="watch-more"]').attributes('aria-label')).toBe('More for this watch')
    await w.get('[data-test="watch-more"]').trigger('click')
    await w.get('[data-test="watch-delete"]').trigger('click')
    expect(w.emitted('delete')).toHaveLength(1)
    w.unmount()
  })
})
