import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { fileURLToPath } from 'node:url'
import { beforeAll, describe, expect, it } from 'vitest'
import { buildFrameLibrary } from '../../../vite/frameLibrary'

const PROMPT = fileURLToPath(new URL('../../../../backend/internal/core/widgetsource/experiment.go', import.meta.url))

/** Stands in for the browser's reading of a colour: it takes the space form of rgb() and hands back hex, and leaves what it does not know as it was. */
function pen() {
  let style = ''
  return {
    get fillStyle() { return style },
    set fillStyle(next: string) {
      const m = /^rgb\((\d+) (\d+) (\d+)\)$/.exec(next)
      if (m) style = '#' + m.slice(1).map((v) => Number(v).toString(16).padStart(2, '0')).join('')
      else if (next.startsWith('#')) style = next
    },
  }
}

describe('the library of the Lab frame', () => {
  let frame: Record<string, any>
  beforeAll(async () => {
    const text = await buildFrameLibrary()
    frame = { document: { createElement: () => ({ getContext: pen }) }, console }
    frame.globalThis = frame
    runInNewContext(text, frame)
  }, 60_000)

  it('gives the frame every name the builder is told of', () => {
    const prompt = readFileSync(PROMPT, 'utf8')
    const names = [...prompt.matchAll(/THREE\.([A-Z]\w+)/g)].map((m) => m[1]!)
    expect(names).toContain('EdgesGeometry')
    for (const name of new Set(names)) expect(frame.THREE[name], name).toBeTypeOf('function')
    expect(frame.stage3d).toBeTypeOf('function')
  })

  it('is the release the builder is told of', () => {
    expect(readFileSync(PROMPT, 'utf8')).toContain(`release ${frame.THREE.REVISION}`)
  })

  it('reads a colour of the page, which three.js alone turns into white', () => {
    expect(new frame.THREE.Color('rgb(255 106 61)').getHexString()).toBe('ff6a3d')
    expect(new frame.THREE.Color('#10141c').getHexString()).toBe('10141c')
    expect(new frame.THREE.Color('tomato').getHexString()).toBe('ff6347')
  })
})
