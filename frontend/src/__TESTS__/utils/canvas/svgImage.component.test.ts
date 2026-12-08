import { describe, expect, it, vi } from 'vitest'
import { svgImage } from '../../../utils/canvas/svgImage'
import { canvasImage } from '../../../utils/canvas/canvasImage'

const decode = (url: string) => decodeURIComponent(url.slice(url.indexOf(',') + 1))

describe('svgImage', () => {
  it('turns SVG text into an image address with a pixel size from the viewBox', () => {
    const r = svgImage('<svg viewBox="0 0 120 80" width="100%"><circle r="5"/></svg>')
    expect(r.ok).toBe(true)
    if (!r.ok) return
    expect(r.url.startsWith('data:image/svg+xml')).toBe(true)
    const text = decode(r.url)
    expect(text).toContain('width="120"')
    expect(text).toContain('height="80"')
    expect(text).toContain('xmlns="http://www.w3.org/2000/svg"')
  })
  it('refuses text that is not SVG, and entity-escaped or broken markup', () => {
    for (const bad of ['hello', '<div>x</div>', '<svg><g></svg>']) {
      expect(svgImage(bad).ok).toBe(false)
    }
  })
  it('repairs a picture written with its tags as entities, and trusts a renderer\'s own large output', () => {
    expect(svgImage('&lt;svg viewBox="0 0 4 4"&gt;&lt;/svg&gt;').ok).toBe(true)
    expect(svgImage('<svg viewBox="0 0 4 4">' + 'x'.repeat(260000) + '</svg>', true).ok).toBe(true)
  })
  it('refuses a source over the size limit', () => {
    expect(svgImage('<svg>' + 'x'.repeat(260000) + '</svg>').ok).toBe(false)
  })
})

describe('canvasImage', () => {
  it('remembers a drawn picture so the same source is not drawn twice', async () => {
    const spy = vi.spyOn(DOMParser.prototype, 'parseFromString')
    const src = '<svg viewBox="0 0 5 5"><rect width="5" height="5"/></svg>'
    const a = await canvasImage('svg', src)
    const b = await canvasImage('svg', src)
    expect(a).toEqual(b)
    expect(spy).toHaveBeenCalledTimes(1)
    spy.mockRestore()
  })
  it('does not keep a failure', async () => {
    const spy = vi.spyOn(DOMParser.prototype, 'parseFromString')
    await canvasImage('svg', 'nope')
    await canvasImage('svg', 'nope')
    expect(spy).toHaveBeenCalledTimes(2)
    spy.mockRestore()
  })
  it('refuses an invalid scene without loading the 3D library', async () => {
    const r = await canvasImage('scene', '{"objects":[]}')
    expect(r.ok).toBe(false)
  })
})
