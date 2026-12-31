import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { fileURLToPath } from 'node:url'
import { beforeAll, describe, expect, it } from 'vitest'
import { AROUND } from '../../lab/land/land'
import { CLIMATES } from '../../lab/land/climates'
import { BEINGS } from '../../lab/life/bodies'
import { BURSTS } from '../../lab/burst/kinds'
import { KINDS } from '../../lab/liquid/kinds'
import { PLACES, STUFF } from '../../lab/physics/materials'
import { HEAT_NAMES } from '../../lab/flat/scale'
import { LOOKS } from '../../lab/space/looks'
import { SURFACES } from '../../lab/looks/surfaces'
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
    frame = { document: { createElement: () => ({ getContext: pen }) }, console, TextDecoder, TextEncoder, WebAssembly, atob }
    frame.globalThis = frame
    runInNewContext(text, frame)
    for (const part of ['effects', 'land', 'space', 'city', 'craft', 'physics'] as const) runInNewContext(await buildFrameLibrary(part), frame)
    // These listen to the page round the frame as they start.
    frame.window = { addEventListener: () => {}, parent: {} }
    for (const part of ['code', 'flat', 'inputs'] as const) runInNewContext(await buildFrameLibrary(part), frame)
  }, 60_000)

  it('gives the frame every name the builder is told of', () => {
    const prompt = readFileSync(PROMPT, 'utf8')
    const names = [...prompt.matchAll(/THREE\.([A-Z]\w+)/g)].map((m) => m[1]!)
    expect(names).toContain('EdgesGeometry')
    for (const name of new Set(names)) expect(frame.THREE[name], name).toBeTypeOf(name === 'DoubleSide' ? 'number' : 'function')
    expect(frame.stage3d).toBeTypeOf('function')
    expect(frame.codepad).toBeTypeOf('function')
    expect(prompt).toContain('onRestart(')
    expect(frame.onRestart).toBeTypeOf('function')
    const effects = [...prompt.matchAll(/\bfx\.([a-z]\w+)\(/g)].map((m) => m[1]!)
    expect(new Set(effects)).toEqual(new Set(['sky', 'water', 'particles', 'texture', 'noise', 'surface', 'box', 'fit', 'city', 'world', 'weather', 'land', 'life', 'liquid', 'burst', 'space', 'beam', 'ship', 'vehicle', 'strike']))
    for (const name of effects) expect(frame.fx[name], name).toBeTypeOf('function')
  })

  it('has every surface the builder is told of, and no other', () => {
    const told = /relief and shine: (.*?)\. Both/.exec(readFileSync(PROMPT, 'utf8'))![1]!.replace(/\(.*?\)/g, '').split(/,| or /).map((w) => w.trim())
    expect(told.sort()).toEqual([...SURFACES].sort())
  })

  it('has every thick liquid the builder is told of, and no other', () => {
    const told = /fx\.liquid\(stage, \{ kind: 'lava'[\s\S]*?kind: (lava, .*?)\. /.exec(readFileSync(PROMPT, 'utf8'))![1]!.replace(/\(.*?\)/g, '').split(/,| or /).map((w) => w.trim())
    expect(told.sort()).toEqual(Object.keys(KINDS).sort())
  })

  it('has every kind of burst the builder is told of, and no other', () => {
    const told = /of your own, which come out .*? kind: (lava .*?)\. height is/.exec(readFileSync(PROMPT, 'utf8'))![1]!.replace(/\(.*?\)/g, '').split(/,| or /).map((w) => w.trim())
    expect(told.sort()).toEqual(Object.keys(BURSTS).sort())
  })

  it('has every climate, setting and being the builder is told of, and no other', () => {
    const prompt = readFileSync(PROMPT, 'utf8')
    const told = (start: RegExp) => start.exec(prompt)![1]!.replace(/\(.*?\)/g, '').split(/,| or /).map((w) => w.trim()).sort()
    expect(told(/climate: (meadow, .*?);/)).toEqual(Object.keys(CLIMATES).sort())
    expect(told(/around: (plain, .*?)\. trees/)).toEqual([...AROUND].sort())
    expect(told(/on fx\.land: (person, .*?)\. Put/)).toEqual([...BEINGS].sort())
  })

  it('has every material and place of a world the builder is told of, and no other', () => {
    const prompt = readFileSync(PROMPT, 'utf8')
    const told = (start: RegExp) => start.exec(prompt)![1]!.replace(/\(.*?\)/g, '').split(/,| or /).map((w) => w.trim()).sort()
    expect(told(/ material: (wood.*?); it decides/)).toEqual(Object.keys(STUFF).sort())
    expect(told(/follows from the request: (.*?)\. Optional/)).toEqual(Object.keys(PLACES).sort())
  })

  it('has every world and flat colour the builder is told of, and no other', () => {
    const prompt = readFileSync(PROMPT, 'utf8')
    const told = (start: RegExp) => start.exec(prompt)![1]!.replace('for a world of another sun ', '').split(/,| or /).map((w) => w.trim()).filter(Boolean).sort()
    expect(told(/The name is (mercury, .*?)\. It goes round/)).toEqual(Object.keys(LOOKS).sort())
    const colors = /colors: (heat, .*?)\. It measures/.exec(prompt)![1]!.replace(/\(.*?\)/g, '').split(/,| or /).map((w) => w.trim())
    expect(colors.sort()).toEqual([...HEAT_NAMES].sort())
    for (const name of ['stage2d', 'plot2d', 'inputs']) expect(frame[name], name).toBeDefined()
  })

  it('is the release the builder is told of', () => {
    expect(readFileSync(PROMPT, 'utf8')).toContain(`release ${frame.THREE.REVISION}`)
  })

  it('has one three.js, which the effects share with the scene', async () => {
    // three.js alone is several times as large.
    expect((await buildFrameLibrary('effects')).length).toBeLessThan(200_000)
    expect(frame.fx.texture(() => 1, { width: 2, height: 2 })).toBeInstanceOf(frame.THREE.DataTexture)
  }, 60_000)

  it('reads a colour of the page, which three.js alone turns into white', () => {
    expect(new frame.THREE.Color('rgb(255 106 61)').getHexString()).toBe('ff6a3d')
    expect(new frame.THREE.Color('#10141c').getHexString()).toBe('10141c')
    expect(new frame.THREE.Color('tomato').getHexString()).toBe('ff6347')
  })
})
