import { describe, expect, it } from 'vitest'
import { accountRef, channelName, regionProblem, sourceProblem } from '../../../utils/newsroom/sourceCheck'
import type { NewsroomSource } from '../../../types/newsroom'

const p = (s: NewsroomSource) => sourceProblem(s)

describe('sourceProblem', () => {
  it('accepts a pasted Telegram link and refuses a short name', () => {
    expect(channelName('https://t.me/s/aipost')).toBe('aipost')
    expect(p({ kind: 'telegram', target: 'https://t.me/s/aipost' })).toBe('')
    expect(p({ kind: 'telegram', target: 'ab' })).not.toBe('')
  })
  it('needs a full https address for a feed or a page', () => {
    expect(p({ kind: 'feed', target: 'http://x.example/feed' })).not.toBe('')
    expect(p({ kind: 'page', target: 'https://x.example/' })).toBe('')
  })
  it('checks the Mastodon server and tag together, accepting a leading #', () => {
    expect(p({ kind: 'mastodon', target: '#golang', instance: 'Mastodon.social' })).toBe('')
    expect(p({ kind: 'mastodon', target: 'go lang', instance: 'mastodon.social' })).toBe('')
    expect(p({ kind: 'mastodon', target: '#go, #rust  vue', instance: 'mastodon.social' })).toBe('')
    expect(p({ kind: 'mastodon', target: 'go la-ng', instance: 'mastodon.social' })).not.toBe('')
    expect(p({ kind: 'mastodon', target: 'golang', instance: 'nothost' })).not.toBe('')
    expect(p({ kind: 'mastodon', target: 'golang' })).not.toBe('')
  })
  it('accepts a news search with no region or a language-COUNTRY region, and refuses another form', () => {
    expect(p({ kind: 'newssearch', target: 'site:reuters.com when:1d' })).toBe('')
    expect(p({ kind: 'newssearch', target: 'inflation', instance: 'en-GB' })).toBe('')
    expect(p({ kind: 'newssearch', target: 'inflation', instance: 'english' })).not.toBe('')
    expect(p({ kind: 'newssearch', target: 'x'.repeat(201) })).not.toBe('')
    expect(regionProblem({ kind: 'newssearch', target: 'x', instance: 'en-gb' })).not.toBe('')
    expect(regionProblem({ kind: 'newssearch', target: 'x' })).toBe('')
  })
  it('accepts plain words for an X search and refuses the operators the source adds itself', () => {
    expect(p({ kind: 'xsearch', target: '"claude code"' })).toBe('')
    expect(p({ kind: 'xsearch', target: 'claude site:reuters.com' })).not.toBe('')
    expect(p({ kind: 'xsearch', target: 'Claude WHEN:1d' })).not.toBe('')
    expect(p({ kind: 'xsearch', target: 'x'.repeat(181) })).toBe('')
    expect(p({ kind: 'xsearch', target: 'x'.repeat(182) })).not.toBe('')
    expect(p({ kind: 'xsearch', target: '' })).toBe('')
  })
  it('reduces a pasted Mastodon account and checks the user name and the server', () => {
    expect(accountRef('@Mastodon@Mastodon.social', '')).toEqual({ user: 'Mastodon', host: 'mastodon.social' })
    expect(accountRef('https://fosstodon.org/@fosstodon/117?x=1', 'mastodon.social')).toEqual({ user: 'fosstodon', host: 'fosstodon.org' })
    expect(accountRef('https://mastodon.social/users/Mastodon', '')).toEqual({ user: 'Mastodon', host: 'mastodon.social' })
    expect(accountRef(' @Mastodon ', 'https://Mastodon.social/')).toEqual({ user: 'Mastodon', host: 'mastodon.social' })
    expect(p({ kind: 'mastodonuser', target: '@Mastodon@mastodon.social' })).toBe('')
    expect(p({ kind: 'mastodonuser', target: 'Mastodon', instance: 'mastodon.social' })).toBe('')
    expect(p({ kind: 'mastodonuser', target: 'Mastodon' })).not.toBe('')
    expect(p({ kind: 'mastodonuser', target: 'a b', instance: 'mastodon.social' })).not.toBe('')
    expect(p({ kind: 'mastodonuser', target: '../x', instance: 'mastodon.social' })).not.toBe('')
    expect(p({ kind: 'mastodonuser', target: 'Mastodon', instance: 'nothost' })).not.toBe('')
    expect(p({ kind: 'mastodonuser', target: '' })).toBe('')
  })
  it('says nothing about an empty field', () => {
    expect(p({ kind: 'feed', target: '' })).toBe('')
  })
})
