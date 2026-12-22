import { beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { ModelHubService } from '../../../services/modelHubService'
import { useModelHub } from '../../../composables/models/useModelHub'

vi.mock('../../../services/modelHubService', () => ({ ModelHubService: { search: vi.fn(), model: vi.fn(), overview: vi.fn() } }))
const later = <T,>() => {
  let resolve!: (v: T) => void
  const promise = new Promise<T>((r) => (resolve = r))
  return { promise, resolve }
}
const some = (n: number, prefix = 'm') => Array.from({ length: n }, (_, i) => ({ id: `o/${prefix}${i}` })) as never

describe('useModelHub', () => {
  const hub = () => effectScope().run(() => useModelHub())!
  beforeEach(() => vi.resetAllMocks())

  it('drops the answer to an older question', async () => {
    const first = later<never>()
    vi.mocked(ModelHubService.search).mockReturnValueOnce(first.promise).mockResolvedValueOnce(some(1, 'new'))
    const h = hub()
    const old = h.search('q', 'downloads')
    await h.search('qwen', 'downloads')
    first.resolve(some(1, 'old'))
    await old
    expect(h.results.value[0]!.id).toBe('o/new0')
    expect(h.searching.value).toBe(false)
  })
  it('offers more while a full page came, up to the most the server gives', async () => {
    vi.mocked(ModelHubService.search).mockImplementation(({ limit }) => Promise.resolve(some(limit)))
    const h = hub()
    await h.search('', 'downloads')
    expect(h.canShowMore.value).toBe(true)
    for (let i = 0; i < 3; i++) await h.showMore()
    expect(ModelHubService.search).toHaveBeenLastCalledWith({ q: '', sort: 'downloads', limit: 96, open: false })
    expect(h.canShowMore.value).toBe(false)
  })
  it('says why a search failed and tries the same one again', async () => {
    vi.mocked(ModelHubService.search).mockRejectedValueOnce(new Error('Hugging Face did not answer')).mockResolvedValueOnce(some(2))
    const h = hub()
    await h.search('qwen', 'updated')
    expect(h.searchError.value).toBe('Hugging Face did not answer.')
    await h.retry()
    expect(h.searchError.value).toBe('')
    expect(h.results.value).toHaveLength(2)
  })
  it('does not open a model that was closed while it was being read', async () => {
    const slow = later<never>()
    vi.mocked(ModelHubService.model).mockReturnValueOnce(slow.promise)
    const h = hub()
    const opening = h.open('a/b')
    h.close()
    slow.resolve({ id: 'a/b' } as never)
    await opening
    expect(h.details.value).toBeNull()
  })
})
