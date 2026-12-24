import { afterEach, describe, expect, it, vi } from 'vitest'
import { ModelHubService } from '../../services/modelHubService'

function answer(body: unknown) {
  const f = vi.fn().mockResolvedValue({ ok: true, status: 200, json: async () => body, text: async () => JSON.stringify(body) })
  vi.stubGlobal('fetch', f)
  return f
}
afterEach(() => vi.unstubAllGlobals())

describe('ModelHubService', () => {
  it('searches with the words, the order and the limit escaped into the address', async () => {
    const f = answer({ models: [{ id: 'a/b' }], more: true })
    expect(await ModelHubService.search({ q: 'qwen & co', sort: 'trending', limit: 24, open: false, kind: '', size: '' })).toEqual({ models: [{ id: 'a/b' }], more: true })
    expect(f.mock.calls[0]![0]).toBe('/admin/api/modelhub/search?q=qwen+%26+co&sort=trending&limit=24')
    await ModelHubService.search({ q: '', sort: 'downloads', limit: 24, open: true, kind: 'vision', size: 'gpu' })
    expect(f.mock.calls[1]![0]).toContain('&open=true&kind=vision&size=gpu')
  })
  it('acts on all downloads, deletes a file and connects an account', async () => {
    const f = answer({ downloads: [] })
    await ModelHubService.pauseAll()
    await ModelHubService.resumeAll()
    await ModelHubService.clearFinished()
    await ModelHubService.deleteFile('d1')
    await ModelHubService.connect('hf_x')
    await ModelHubService.disconnect()
    const at = '/admin/api/modelhub'
    expect(f.mock.calls.map((c) => `${c[1].method} ${c[0]}`)).toEqual([
      `POST ${at}/downloads/pause`, `POST ${at}/downloads/resume`, `DELETE ${at}/downloads`, `DELETE ${at}/downloads/d1/file`, `PUT ${at}/account`, `DELETE ${at}/account`,
    ])
  })
  it('opens one model by owner and name', async () => {
    const f = answer({ id: 'a/b', choices: [] })
    await ModelHubService.model('a/b')
    expect(f.mock.calls[0]![0]).toBe('/admin/api/modelhub/model?id=a%2Fb')
  })
  it('asks for a download, and pauses, resumes and removes one', async () => {
    let f = answer({ id: 'd1' })
    await ModelHubService.start('a/b', 'x.gguf')
    expect(f.mock.calls[0]![0]).toBe('/admin/api/modelhub/downloads')
    expect(JSON.parse(f.mock.calls[0]![1].body)).toEqual({ repo: 'a/b', choice: 'x.gguf' })
    await ModelHubService.resume('d1')
    expect(f.mock.calls[1]![0]).toBe('/admin/api/modelhub/downloads/d1/resume')
    f = answer({ downloads: [] })
    expect(await ModelHubService.pause('d1')).toEqual([])
    expect(await ModelHubService.remove('d1')).toEqual([])
    expect(f.mock.calls.map((c) => [c[0], c[1].method])).toEqual([['/admin/api/modelhub/downloads/d1/pause', 'POST'], ['/admin/api/modelhub/downloads/d1', 'DELETE']])
  })
})
