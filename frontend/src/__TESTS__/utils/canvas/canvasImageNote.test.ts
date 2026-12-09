import { describe, expect, it, vi } from 'vitest'

// three.js needs WebGL, which a unit test has not got: the renderer is stood in for, so only the note about left-out objects is under test.
vi.mock('../../../utils/canvas/sceneRender', () => ({ renderScene: () => ({ ok: true, url: 'data:image/png;base64,AA' }) }))

import { canvasImage } from '../../../utils/canvas/canvasImage'

describe('canvasImage scene note', () => {
  it('says how many objects with no known shape were left out, and nothing when none were', async () => {
    const some = await canvasImage('scene', '{"objects":[{"shape":"box"},{"shape":"teapot"},{"shape":"kettle"}]}')
    expect(some.ok && some.note).toBe('2 objects with no known shape were left out.')
    const one = await canvasImage('scene', '{"objects":[{"shape":"box"},{"shape":"teapot"}]}')
    expect(one.ok && one.note).toBe('1 object with no known shape was left out.')
    const none = await canvasImage('scene', '{"objects":[{"shape":"box"}]}')
    expect(none.ok && none.note).toBeUndefined()
  })
})
