import { describe, expect, it } from 'vitest'
import { exportCanvas } from '../../../utils/canvas/canvasExport'

// A scene as a file: the model formats are made from a fresh world with no labels, ground or lights. A drawing's PNG needs a real browser (decoding an image),
// so it is checked in e2e/assistant-canvas.visual.spec.ts.
const SCENE = JSON.stringify({ objects: [
  { shape: 'box', size: 2 }, { shape: 'sphere', position: [3, 0, 0] }, { shape: 'text', text: 'label', position: [0, 3, 0] },
] })
const bytes = async (b: Blob) => new Uint8Array(await b.arrayBuffer())

describe('exportCanvas', () => {
  it('saves the source as it was written, under the name its kind is loaded by', async () => {
    const a = await exportCanvas('scene', SCENE, 'source', '')
    expect(a.filename).toBe('scene.scene.json')
    expect(await a.blob.text()).toBe(SCENE)
    expect((await exportCanvas('svg', '<svg/>', 'source', '')).filename).toBe('drawing.svg')
    expect((await exportCanvas('mermaid', 'flowchart TD\nA-->B', 'source', '')).filename).toBe('diagram.mmd')
  })
  it('makes an OBJ with the solids and without the label, ground or lights', async () => {
    const { blob, filename } = await exportCanvas('scene', SCENE, 'obj', '')
    const text = await blob.text()
    expect(filename).toBe('scene.obj')
    expect(text).toMatch(/^v /m)
    expect(text.match(/^o /gm)?.length ?? 0).toBeLessThanOrEqual(2)
  })
  it('makes a binary STL whose size matches its triangles', async () => {
    const { blob } = await exportCanvas('scene', SCENE, 'stl', '')
    const data = await bytes(blob)
    const triangles = new DataView(data.buffer).getUint32(80, true)
    expect(triangles).toBeGreaterThan(0)
    expect(data.length).toBe(84 + triangles * 50)
  })
  it('makes a binary glTF', async () => {
    const { blob, filename } = await exportCanvas('scene', SCENE, 'glb', '')
    expect(filename).toBe('scene.glb')
    expect(new TextDecoder().decode((await bytes(blob)).slice(0, 4))).toBe('glTF')
  })
  it('refuses a scene that cannot be read, so nothing empty is saved', async () => {
    await expect(exportCanvas('scene', 'not json', 'glb', '')).rejects.toThrow()
  })
})
