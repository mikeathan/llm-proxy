import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NewsroomWatchEditor from '../../../components/newsroom/NewsroomWatchEditor.vue'
import type { NewsroomWatch } from '../../../types/newsroom'

const watch = (instance?: string): NewsroomWatch => ({
  id: 1, name: 'Economy', interval: '1h0m0s', max_age: '72h0m0s', enabled: true,
  sources: [{ kind: 'newssearch', target: 'inflation', ...(instance === undefined ? {} : { instance }) }],
})
const mountEditor = (w: NewsroomWatch) => mount(NewsroomWatchEditor, { props: { watch: w, channels: [], saving: false, error: '' }, global: { stubs: { Icon: true } } })

describe('NewsroomWatchEditor, what the watch learned', () => {
  it('lists the posts the owner judged, removes one marked by mistake, and saves the rest', async () => {
    const w = mountEditor({ ...watch(), examples: { want: ['Qwen4 released'], skip: ['Meme: AGI pilled', 'Promo credits'] } })
    const block = w.get('[data-test="watch-examples"]')
    expect(block.text()).toContain('Qwen4 released')
    expect(block.text()).toContain('Meme: AGI pilled')
    await w.get('[aria-label="Remove Meme: AGI pilled"]').trigger('click')
    await w.get('form').trigger('submit')
    expect(w.emitted('save')![0]![0]).toMatchObject({ examples: { want: ['Qwen4 released'], skip: ['Promo credits'] } })
  })

  it('says nothing about examples until the owner has judged a post', () => {
    expect(mountEditor(watch()).find('[data-test="watch-examples"]').exists()).toBe(false)
  })
})

describe('NewsroomWatchEditor, news search source', () => {
  it('asks for a region next to the search words, with the default said in the hint', () => {
    const w = mountEditor(watch())
    expect(w.text()).toContain('Region')
    expect(w.find('input[placeholder="en-US"]').exists()).toBe(true)
    expect(w.text()).toContain('Empty means en-US')
  })

  it('shows a region problem under the region, not under the search words', () => {
    const w = mountEditor(watch('english'))
    expect(w.text()).toContain('A region is a language and a country such as en-GB or en-US.')
    expect(w.find('input[placeholder="en-US"]').attributes('aria-invalid')).toBe('true')
  })
})

describe('NewsroomWatchEditor, X search source', () => {
  const xWatch = (target: string): NewsroomWatch => ({ ...watch(), sources: [{ kind: 'xsearch', target }] })

  it('has no region, says where the posts come from, and saves the words as typed', async () => {
    const w = mountEditor(xWatch('"claude code"'))
    expect(w.find('input[placeholder="en-US"]').exists()).toBe(false)
    expect(w.text()).toContain("Google's index of public X posts")
    await w.get('form').trigger('submit')
    expect(w.emitted('save')![0]![0]).toMatchObject({ sources: [{ kind: 'xsearch', target: '"claude code"' }] })
  })

  it('shows the operator problem under the search words', () => {
    const w = mountEditor(xWatch('claude site:reuters.com'))
    expect(w.text()).toContain('Leave out site: and when:')
  })
})

describe('NewsroomWatchEditor, Mastodon account source', () => {
  const accountWatch = (target: string, instance?: string): NewsroomWatch => ({
    ...watch(),
    sources: [{ kind: 'mastodonuser', target, ...(instance === undefined ? {} : { instance }) }],
  })

  it('asks for the server, keeps it on save, and has no region', async () => {
    const w = mountEditor(accountWatch('Mastodon', 'mastodon.social'))
    expect(w.text()).toContain('Server')
    expect(w.find('input[placeholder="en-US"]').exists()).toBe(false)
    await w.get('form').trigger('submit')
    expect(w.emitted('save')![0]![0]).toMatchObject({ sources: [{ kind: 'mastodonuser', target: 'Mastodon', instance: 'mastodon.social' }] })
  })

  it('takes a whole pasted address with no server field filled in', async () => {
    const w = mountEditor(accountWatch('@Mastodon@mastodon.social'))
    await w.get('form').trigger('submit')
    expect(w.emitted('save')![0]![0]).toMatchObject({ sources: [{ kind: 'mastodonuser', target: '@Mastodon@mastodon.social' }] })
  })

  it('shows a missing server under the server field', () => {
    expect(mountEditor(accountWatch('Mastodon')).text()).toContain('Type the Mastodon server')
  })
})

describe('NewsroomWatchEditor, several Mastodon tags', () => {
  const tagWatch = (target: string): NewsroomWatch => ({ ...watch(), sources: [{ kind: 'mastodon', target, instance: 'mastodon.social' }] })

  it('saves tags typed with spaces or commas as one source per tag, on the same server', async () => {
    const w = mountEditor(tagWatch('#go rust, go vue'))
    await w.get('form').trigger('submit')
    expect(w.emitted('save')![0]![0]).toMatchObject({
      sources: [
        { kind: 'mastodon', target: 'go', instance: 'mastodon.social' },
        { kind: 'mastodon', target: 'rust', instance: 'mastodon.social' },
        { kind: 'mastodon', target: 'vue', instance: 'mastodon.social' },
      ],
    })
  })

  it('refuses to save when the tags would pass the source limit', async () => {
    const w = mountEditor(tagWatch('a b c d e f g h i j k'))
    await w.get('form').trigger('submit')
    expect(w.emitted('save')).toBeUndefined()
    expect(w.get('[data-test="too-many-sources"]').text()).toContain('These make 11 sources; a watch keeps at most 10.')
  })
})
