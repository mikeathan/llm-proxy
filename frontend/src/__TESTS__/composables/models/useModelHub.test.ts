import { beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { ModelHubService } from '../../../services/modelHubService'
import type { ModelHubSort } from '../../../types/modelHub'
import { useModelHub } from '../../../composables/models/useModelHub'

vi.mock('../../../services/modelHubService', () => ({ ModelHubService: { search: vi.fn(), model: vi.fn(), overview: vi.fn() } }))
const later = <T,>() => {
  let resolve!: (v: T) => void
  const promise = new Promise<T>((r) => (resolve = r))
  return { promise, resolve }
}
const some = (n: number, prefix = 'm', more = false) => ({ more, models: Array.from({ length: n }, (_, i) => ({ id: `o/${prefix}${i}` })) }) as never
const ask = (q: string, sort: ModelHubSort = 'downloads') => ({ q, sort, open: false, kind: '', size: '' }) as const

describe('useModelHub', () => {
  const hub = () => effectScope().run(() => useModelHub())!
  beforeEach(() => vi.resetAllMocks())

  it('drops the answer to an older question', async () => {
    const first = later<never>()
    vi.mocked(ModelHubService.search).mockReturnValueOnce(first.promise).mockResolvedValueOnce(some(1, 'new'))
    const h = hub()
    const old = h.search(ask('q'))
    await h.search(ask('qwen'))
    first.resolve(some(1, 'old'))
    await old
    expect(h.results.value[0]!.id).toBe('o/new0')
    expect(h.searching.value).toBe(false)
  })
  it('offers more while the hub has more, up to the most the server gives', async () => {
    vi.mocked(ModelHubService.search).mockImplementation(({ limit }) => Promise.resolve(some(limit - 3, 'm', true)))
    const h = hub()
    await h.search(ask(''))
    expect(h.canShowMore.value).toBe(true)
    for (let i = 0; i < 3; i++) await h.showMore()
    expect(ModelHubService.search).toHaveBeenLastCalledWith({ q: '', sort: 'downloads', limit: 96, open: false, kind: '', size: '' })
    expect(h.canShowMore.value).toBe(false)
  })
  it('says why a search failed and tries the same one again', async () => {
    vi.mocked(ModelHubService.search).mockRejectedValueOnce(new Error('Hugging Face did not answer')).mockResolvedValueOnce(some(2))
    const h = hub()
    await h.search(ask('qwen', 'updated'))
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
