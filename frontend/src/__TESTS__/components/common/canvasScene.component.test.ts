import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

interface Fake { ended: boolean; turned: number[]; shown: number; onScreen: boolean[]; onEnd: () => void }
const started: Fake[] = []
let free = true
let waiter: (() => void) | null = null
vi.mock('../../../utils/canvas/sceneRender', () => ({ renderScene: () => ({ ok: true, url: 'data:image/png;base64,AA' }) }))
vi.mock('../../../utils/canvas/liveScene', () => ({
  waitForSlot: (retry: () => void) => { waiter = retry; return () => { waiter = null } },
  startLive: (_host: unknown, _scene: unknown, _motion: boolean, onEnd: () => void) => {
    if (!free) return null
    const f: Fake = { ended: false, turned: [], shown: 0, onScreen: [], onEnd }
    started.push(f)
    return {
      turn: (d: number) => f.turned.push(d),
      snapshot: () => 'data:image/png;base64,LIVE',
      setScene: () => { f.shown++ },
      setOnScreen: (on: boolean) => f.onScreen.push(on),
      end: () => { if (f.ended) return; f.ended = true; f.onEnd() },
    }
  },
}))
import CanvasView from '../../../components/common/display/CanvasView.vue'

const SCENE = '{"objects":[{"shape":"box"}]}'
const SVG = '<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"/></svg>'
let report: (on: boolean) => void = () => {}

beforeEach(() => {
  started.length = 0
  free = true
  waiter = null
  vi.stubGlobal('IntersectionObserver', class {
    constructor(cb: (e: { isIntersecting: boolean }[]) => void) { report = (on) => cb([{ isIntersecting: on }]) }
    observe() {}
    unobserve() {}
    disconnect() {}
  })
})
afterEach(() => vi.unstubAllGlobals())

async function live(props: { kind: 'scene' | 'svg'; source: string }) {
  const w = mount(CanvasView, { props, attachTo: document.body })
  await flushPromises()
  report(true)
  await flushPromises()
  return w
}

describe('CanvasView scene', () => {
  it('is not drawn on a forced white page, and a diagram is not a scene frame', async () => {
    const w = mount(CanvasView, { props: { kind: 'scene', source: SCENE } })
    await flushPromises()
    expect(w.get('[data-test="canvas-frame"]').classes()).toContain('canvas-frame--scene')
    const svg = mount(CanvasView, { props: { kind: 'svg', source: SVG } })
    await flushPromises()
    expect(svg.get('[data-test="canvas-frame"]').classes()).not.toContain('canvas-frame--scene')
  })
  it('goes live on screen, hides the still, pauses off screen and ends on unmount', async () => {
    const w = await live({ kind: 'scene', source: SCENE })
    expect(started).toHaveLength(1)
    expect(w.get('img').classes()).toContain('invisible')
    report(false)
    expect(started[0]?.onScreen).toEqual([false])
    expect(started[0]?.ended).toBe(false)
    w.unmount()
    expect(started[0]?.ended).toBe(true)
  })
  it('shows the still again when the view ends by itself, and follows a changed source on the same view', async () => {
    const w = await live({ kind: 'scene', source: SCENE })
    await w.setProps({ source: '{"objects":[{"shape":"sphere"}]}' })
    await flushPromises()
    expect(started).toHaveLength(1)
    expect(started[0]?.shown).toBe(1)
    started[0]?.onEnd()
    await flushPromises()
    expect(w.get('img').classes()).not.toContain('invisible')
  })
  it('waits when no context is free and starts when one is', async () => {
    free = false
    const w = await live({ kind: 'scene', source: SCENE })
    expect(started).toHaveLength(0)
    expect(waiter).not.toBeNull()
    free = true
    waiter?.()
    await flushPromises()
    expect(started).toHaveLength(1)
    expect(w.get('img').classes()).toContain('invisible')
  })
  it('turns the live view with the buttons and downloads the view as it is', async () => {
    const w = await live({ kind: 'scene', source: SCENE })
    await w.findAll('button')[1]?.trigger('click')
    expect(started[0]?.turned).toEqual([45])
    const link = w.get('[data-test="canvas-download"]')
    let href = ''
    link.element.addEventListener('click', (e) => { href = (e.currentTarget as HTMLAnchorElement).href; e.preventDefault() })
    await link.trigger('click')
    expect(href).toContain('LIVE')
  })
  it('does not start a view for a frame that left the screen while the scene chunk loaded', async () => {
    mount(CanvasView, { props: { kind: 'scene', source: SCENE }, attachTo: document.body })
    await flushPromises()
    report(true)
    report(false)
    await flushPromises()
    expect(started).toHaveLength(0)
  })
  it('never goes live for a diagram', async () => {
    await live({ kind: 'svg', source: SVG })
    expect(started).toHaveLength(0)
  })
})
