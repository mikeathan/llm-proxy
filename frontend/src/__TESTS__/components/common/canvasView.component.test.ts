import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import MarkdownViewer from '../../../components/common/display/MarkdownViewer.vue'
import FileEditor from '../../../components/AgentIde/workspace/FileEditor.vue'
import { CANVAS_EXPORTS, CANVAS_PIN, CANVAS_SAVE } from '../../../constants/canvas'
import CanvasView from '../../../components/common/display/CanvasView.vue'

const SVG = '<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"/></svg>'

describe('CanvasView', () => {
  it('draws an svg as an image, never as markup in the page', async () => {
    const w = mount(CanvasView, { props: { kind: 'svg', source: SVG } })
    await flushPromises()
    expect(w.find('img').attributes('src')).toContain('data:image/svg+xml')
    expect(w.find('svg').exists()).toBe(false)
  })
  it('says why and keeps the source when it cannot be drawn', async () => {
    const w = mount(CanvasView, { props: { kind: 'svg', source: '<b>not svg</b>' } })
    await flushPromises()
    expect(w.find('[data-test="canvas-problem"]').exists()).toBe(true)
    expect(w.find('img').exists()).toBe(false)
    expect(w.find('pre').text()).toBe('<b>not svg</b>')
  })
  it('offers Pin only in an answer where the chat provides it, and says Pinned only once it has worked', async () => {
    expect(mount(CanvasView, { props: { kind: 'svg', source: SVG } }).find('[data-test="canvas-pin"]').exists()).toBe(false)
    const calls: unknown[] = []
    let result = false
    const provide = { [CANVAS_PIN as symbol]: async (c: unknown) => { calls.push(c); return result } }
    const w = mount(CanvasView, { props: { kind: 'svg', source: SVG }, global: { provide } })
    await flushPromises()
    await w.get('[data-test="canvas-pin"]').trigger('click')
    await flushPromises()
    expect(calls).toEqual([{ kind: 'svg', source: SVG }])
    expect(w.get('[data-test="canvas-pin"]').text()).toBe('Pin to dashboard')
    result = true
    await w.get('[data-test="canvas-pin"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="canvas-pin"]').text()).toBe('Pinned')
    expect(w.get('[data-test="canvas-pin"]').attributes('disabled')).toBeDefined()
  })
  it('offers the source and a PNG of a drawing in an answer, and a model file for a scene, but never on a card or a preview', async () => {
    const svg = mount(CanvasView, { props: { kind: 'svg', source: SVG } })
    await flushPromises()
    expect(svg.findAll('button.canvas-export').map((b) => b.text())).toEqual(['PNG', 'Source'])
    // A scene draws only where there is WebGL (e2e checks it); what it offers is the table.
    expect([...CANVAS_EXPORTS.scene]).toEqual(['glb', 'obj', 'stl', 'source'])
    for (const variant of ['card', 'preview'] as const) {
      const w = mount(CanvasView, { props: { kind: 'svg', source: SVG, variant } })
      await flushPromises()
      expect(w.find('button.canvas-export').exists()).toBe(false)
    }
  })
  it('offers Save to workspace only where the chat provides it, and saves the canvas as it was written', async () => {
    expect(mount(CanvasView, { props: { kind: 'svg', source: SVG } }).find('[data-test="canvas-save"]').exists()).toBe(false)
    const saved: unknown[] = []
    const provide = { [CANVAS_SAVE as symbol]: async (c: unknown) => { saved.push(c); return 'canvases/x.svg' } }
    const w = mount(CanvasView, { props: { kind: 'svg', source: SVG }, global: { provide } })
    await flushPromises()
    await w.get('[data-test="canvas-save"]').trigger('click')
    await flushPromises()
    expect(saved).toEqual([{ kind: 'svg', source: SVG }])
  })
  it('draws a card or a preview as the picture alone, with no Pin and no source', async () => {
    const provide = { [CANVAS_PIN as symbol]: async () => true }
    for (const variant of ['card', 'preview'] as const) {
      const w = mount(CanvasView, { props: { kind: 'svg', source: SVG, variant }, global: { provide } })
      await flushPromises()
      expect(w.find('[data-test="canvas-pin"]').exists()).toBe(false)
      expect(w.find('details').exists()).toBe(false)
    }
  })
})

describe('MarkdownViewer canvases', () => {
  const reply = 'Here it is:\n```svg\n' + SVG + '\n```\nDone.'
  it('keeps code blocks as code unless canvas is on', () => {
    const w = mount(MarkdownViewer, { props: { content: reply } })
    expect(w.find('[data-test="canvas-view"]').exists()).toBe(false)
    expect(w.find('pre').exists()).toBe(true)
  })
  it('draws a closed block as a canvas between the prose, also when the whole reply is wrapped in a fence', async () => {
    const w = mount(MarkdownViewer, { props: { content: reply, canvas: true } })
    await flushPromises()
    expect(w.findAll('[data-test="canvas-view"]')).toHaveLength(1)
    expect(w.text()).toContain('Here it is:')
    expect(w.text()).toContain('Done.')
    const wrapped = mount(MarkdownViewer, { props: { content: '```markdown\n' + reply + '\n```', canvas: true } })
    await flushPromises()
    expect(wrapped.findAll('[data-test="canvas-view"]')).toHaveLength(1)
  })
  it('leaves a block that is still streaming as code', () => {
    const w = mount(MarkdownViewer, { props: { content: 'x\n```mermaid\ngraph TD', canvas: true } })
    expect(w.find('[data-test="canvas-view"]').exists()).toBe(false)
  })
})

describe('FileEditor pictures', () => {
  it('shows an image file from its own address and has no text area', () => {
    const w = mount(FileEditor, { props: { workspace: 'ws', filename: 'a/pic.PNG', content: '', loading: false } })
    expect(w.get('img').attributes('src')).toBe('/admin/api/dispatcher/workspaces/ws/files/a/pic.PNG?raw=1')
    expect(w.find('textarea').exists()).toBe(false)
  })
  it('opens an svg file as its picture, with the text one switch away', async () => {
    const w = mount(FileEditor, { props: { workspace: 'ws', filename: 'logo.svg', content: SVG, loading: false } })
    await flushPromises()
    expect(w.find('[data-test="canvas-preview"]').exists()).toBe(true)
    expect(w.find('textarea').exists()).toBe(false)
    await w.findAll('[role="radio"]')[1]!.trigger('click')
    expect(w.get('textarea').element.value).toBe(SVG)
  })
  it('keeps a plain text file a plain editor', () => {
    const w = mount(FileEditor, { props: { workspace: 'ws', filename: 'notes.txt', content: 'hi', loading: false } })
    expect(w.find('textarea').exists()).toBe(true)
    expect(w.find('[role="radio"]').exists()).toBe(false)
  })
})

describe('FileEditor, a picture file', () => {
  it('offers Pin to dashboard on a picture the card can show, and not on one it cannot', async () => {
    const png = mount(FileEditor, { props: { workspace: 'ws', filename: 'snaps/door.png', content: '', loading: false } })
    expect(png.find('[data-test="image-pin"]').exists()).toBe(true)
    const bmp = mount(FileEditor, { props: { workspace: 'ws', filename: 'old.bmp', content: '', loading: false } })
    expect(bmp.find('[data-test="image-viewer"]').exists()).toBe(true)
    expect(bmp.find('[data-test="image-pin"]').exists()).toBe(false)
  })
})
