import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

interface Fake { tops: number; ended: boolean; turned: number[]; zoomed: number[]; resets: number; expanded: boolean[]; hint: () => void; shown: number; onScreen: boolean[]; onEnd: () => void }
const started: Fake[] = []
let free = true
let waiter: (() => void) | null = null
vi.mock('../../../utils/canvas/sceneRender', () => ({ renderScene: () => ({ ok: true, url: 'data:image/png;base64,AA' }) }))
vi.mock('../../../utils/canvas/liveScene', () => ({
  waitForSlot: (retry: () => void) => { waiter = retry; return () => { waiter = null } },
  startLive: (_host: unknown, _scene: unknown, _motion: boolean, onEnd: () => void, hint: () => void) => {
    if (!free) return null
    const f: Fake = { tops: 0, ended: false, turned: [], zoomed: [], resets: 0, expanded: [], hint, shown: 0, onScreen: [], onEnd }
    started.push(f)
    return {
      turn: (d: number) => f.turned.push(d),
      zoom: (z: number) => f.zoomed.push(z),
      reset: () => { f.resets++ },
      top: () => { f.tops++ },
      setExpanded: (on: boolean) => f.expanded.push(on),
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
    await w.get('[aria-label="Turn right"]').trigger('click')
    expect(started[0]?.turned).toEqual([45])
    const link = w.get('[data-test="canvas-download"]')
    let href = ''
    link.element.addEventListener('click', (e) => { href = (e.currentTarget as HTMLAnchorElement).href; e.preventDefault() })
    await link.trigger('click')
    expect(href).toContain('LIVE')
  })
  it('keeps the controls beside the frame (an image to a screen reader), and zoom and reset reach the live view', async () => {
    const w = await live({ kind: 'scene', source: SCENE })
    expect(w.get('[data-test="canvas-frame"]').find('button').exists()).toBe(false)
    await w.get('[data-test="canvas-zoom-in"]').trigger('click')
    await w.get('[data-test="canvas-zoom-out"]').trigger('click')
    await w.get('[data-test="canvas-reset"]').trigger('click')
    expect(started[0]?.zoomed).toEqual([1.25, 1 / 1.25])
    expect(started[0]?.resets).toBe(1)
  })
  it('looks straight down on the live view from the Top button', async () => {
    const w = await live({ kind: 'scene', source: SCENE })
    await w.get('[data-test="canvas-top"]').trigger('click')
    expect(started[0]?.tops).toBe(1)
  })
  it('offers no zoom or reset while only the still shows, but still expands and turns', async () => {
    free = false
    const w = await live({ kind: 'scene', source: SCENE })
    expect(w.find('[data-test="canvas-zoom-in"]').exists()).toBe(false)
    expect(w.find('[data-test="canvas-reset"]').exists()).toBe(false)
    expect(w.find('[data-test="canvas-expand"]').exists()).toBe(true)
    expect(w.find('[aria-label="Turn left"]').exists()).toBe(true)
  })
  it('says how to zoom when a plain wheel is left to the page, and the hint goes by itself', async () => {
    vi.useFakeTimers()
    const w = await live({ kind: 'scene', source: SCENE })
    started[0]?.hint()
    await w.vm.$nextTick()
    expect(w.find('[data-test="canvas-hint"]').exists()).toBe(true)
    vi.advanceTimersByTime(2000)
    await w.vm.$nextTick()
    expect(w.find('[data-test="canvas-hint"]').exists()).toBe(false)
    vi.useRealTimers()
  })
  it('expands over the window without ending the live view, closes with Escape, gives focus back and frees the page scroll', async () => {
    const root = document.createElement('div'); root.id = 'app'; document.body.append(root)
    const w = await live({ kind: 'scene', source: SCENE })
    await w.get('[data-test="canvas-expand"]').trigger('click')
    await flushPromises()
    expect(root.hasAttribute('inert')).toBe(true)
    expect(document.body.querySelector('[role="dialog"]')?.getAttribute('aria-modal')).toBe('true')
    const stage = document.body.querySelector('[role="dialog"]')
    expect(stage?.parentElement).toBe(document.body)
    expect(stage?.getAttribute('role')).toBe('dialog')
    expect(document.body.style.overflow).toBe('hidden')
    expect(started).toHaveLength(1)
    expect(started[0]?.ended).toBe(false)
    expect(started[0]?.expanded[(started[0]?.expanded.length ?? 0) - 1]).toBe(true)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(document.body.style.overflow).toBe('')
    expect(root.hasAttribute('inert')).toBe(false)
    root.remove()
    expect(started[0]?.expanded[(started[0]?.expanded.length ?? 0) - 1]).toBe(false)
    expect(started[0]?.ended).toBe(false)
    expect(document.activeElement).toBe(w.get('[data-test="canvas-expand"]').element)
    w.unmount()
  })
  it('frees the page scroll when it is removed while expanded', async () => {
    const w = await live({ kind: 'scene', source: SCENE })
    const root = document.createElement('div'); root.id = 'app'; document.body.append(root)
    await w.get('[data-test="canvas-expand"]').trigger('click')
    await flushPromises()
    w.unmount()
    expect(document.body.style.overflow).toBe('')
    expect(root.hasAttribute('inert')).toBe(false)
    root.remove()
  })
  it('closes the overlay and frees the page when the picture goes away while expanded', async () => {
    const w = await live({ kind: 'scene', source: SCENE })
    const root = document.createElement('div'); root.id = 'app'; document.body.append(root)
    await w.get('[data-test="canvas-expand"]').trigger('click')
    await flushPromises()
    expect(root.hasAttribute('inert')).toBe(true)
    await w.setProps({ source: '{"objects":[' })
    await flushPromises()
    expect(document.body.style.overflow).toBe('')
    expect(root.hasAttribute('inert')).toBe(false)
    root.remove()
    w.unmount()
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
