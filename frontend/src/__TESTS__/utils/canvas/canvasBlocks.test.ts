import { describe, expect, it } from 'vitest'
import { canvasKindOfFile, hasCanvas, isRasterImageFile, splitCanvasBlocks, unwrapReply } from '../../../utils/canvas/canvasBlocks'

describe('splitCanvasBlocks', () => {
  it('keeps a plain reply as one markdown run', () => {
    expect(splitCanvasBlocks('hello\n\nworld')).toEqual([{ type: 'markdown', text: 'hello\n\nworld' }])
  })
  it('lifts a closed mermaid block out between two runs of prose', () => {
    const got = splitCanvasBlocks('Here:\n```mermaid\ngraph TD\n A-->B\n```\nDone')
    expect(got).toEqual([
      { type: 'markdown', text: 'Here:' },
      { type: 'canvas', kind: 'mermaid', source: 'graph TD\n A-->B' },
      { type: 'markdown', text: 'Done' },
    ])
  })
  it('lifts svg and scene blocks', () => {
    const got = splitCanvasBlocks('```svg\n<svg/>\n```\n```scene\n{"objects":[]}\n```')
    expect(got.map((s) => (s.type === 'canvas' ? s.kind : s.type))).toEqual(['svg', 'scene'])
  })
  it('leaves an unclosed block (still streaming) as markdown', () => {
    const text = 'x\n```mermaid\ngraph TD'
    expect(splitCanvasBlocks(text)).toEqual([{ type: 'markdown', text }])
  })
  it('leaves another language alone, including a canvas fence shown inside it', () => {
    const text = '````markdown\n```mermaid\ngraph TD\n```\n````'
    expect(splitCanvasBlocks(text)).toEqual([{ type: 'markdown', text }])
    expect(splitCanvasBlocks('```js\nconst a = 1\n```')).toEqual([{ type: 'markdown', text: '```js\nconst a = 1\n```' }])
  })
  it('takes an xml or html fence that holds an svg for a picture, and no other', () => {
    expect(splitCanvasBlocks('```xml\n<?xml version="1.0"?>\n<svg viewBox="0 0 1 1"/>\n```')[0]).toMatchObject({ type: 'canvas', kind: 'svg' })
    expect(splitCanvasBlocks('```html\n<svg/>\n```')[0]).toMatchObject({ type: 'canvas', kind: 'svg' })
    expect(splitCanvasBlocks('```html\n<div>x</div>\n```')[0]!.type).toBe('markdown')
  })
  it('finds a canvas in a reply wrapped whole in a markdown fence once it is unwrapped', () => {
    const wrapped = '```markdown\nHi\n```svg\n<svg/>\n```\n```'
    expect(splitCanvasBlocks(unwrapReply(wrapped)).some((s) => s.type === 'canvas')).toBe(true)
  })
  it('never takes an object-prototype word for a fence', () => {
    expect(splitCanvasBlocks('```constructor\nx\n```')[0]!.type).toBe('markdown')
    expect(splitCanvasBlocks('```__proto__\nx\n```')[0]!.type).toBe('markdown')
  })
  it('matches the fence word in any case and ignores a longer word', () => {
    expect(splitCanvasBlocks('```SVG\n<svg/>\n```')[0]).toMatchObject({ type: 'canvas', kind: 'svg' })
    expect(splitCanvasBlocks('```svgx\n<svg/>\n```')[0]!.type).toBe('markdown')
  })
})

describe('file helpers', () => {
  it('knows what a file draws as', () => {
    expect(canvasKindOfFile('a/b.SVG')).toBe('svg')
    expect(canvasKindOfFile('flow.mmd')).toBe('mermaid')
    expect(canvasKindOfFile('house.scene.json')).toBe('scene')
    expect(canvasKindOfFile('data.json')).toBeNull()
  })
  it('knows image files', () => {
    expect(isRasterImageFile('x.PNG')).toBe(true)
    expect(isRasterImageFile('x.txt')).toBe(false)
    expect(isRasterImageFile('x.svg')).toBe(false)
  })
  it('hasCanvas is a cheap pre-check', () => {
    expect(hasCanvas('```mermaid\nx\n```')).toBe(true)
    expect(hasCanvas('nothing here')).toBe(false)
  })
})
