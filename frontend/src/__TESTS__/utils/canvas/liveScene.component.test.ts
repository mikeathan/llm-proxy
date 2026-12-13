import { beforeEach, describe, expect, it, vi } from 'vitest'
import { Vector3 } from 'three'

const { made, FakeGl } = vi.hoisted(() => {
  const made: { camera?: import('three').PerspectiveCamera; domElement: HTMLCanvasElement; renders: number; loop: (() => void) | null; disposed: boolean }[] = []
  class FakeGl {
    domElement = document.createElement('canvas')
    renders = 0
    loop: (() => void) | null = null
    constructor() { made.push(this) }
    setPixelRatio() {}
    setSize() {}
    setClearColor() {}
    camera?: import('three').PerspectiveCamera
    render(_world: unknown, camera?: import('three').PerspectiveCamera) { this.renders++; this.camera = camera }
    setAnimationLoop(fn: (() => void) | null) { this.loop = fn }
    dispose() { this.disposed = true }
    disposed = false
  }
  return { made, FakeGl }
})
vi.mock('three', async (orig) => ({ ...(await orig<typeof import('three')>()), WebGLRenderer: FakeGl }))
class FakeResize { observe() {} disconnect() {} }

let startLive: typeof import('../../../utils/canvas/liveScene').startLive
import { parseScene } from '../../../utils/canvas/scene'

const parsed = parseScene('{"objects":[{"shape":"box"},{"shape":"sphere","position":[3,0,0]}]}')
const scene = parsed.ok ? parsed.scene : (() => { throw new Error('scene') })()
const host = () => { const el = document.createElement('div'); Object.defineProperty(el, 'clientWidth', { value: 400 }); Object.defineProperty(el, 'clientHeight', { value: 250 }); document.body.append(el); return el }

// A fresh module per test: the pool of contexts lives in the module.
beforeEach(async () => {
  vi.stubGlobal('ResizeObserver', FakeResize)
  made.length = 0
  vi.resetModules()
  startLive = (await import('../../../utils/canvas/liveScene')).startLive
})

describe('startLive', () => {
  it('draws once, on the host, and reduced motion does not loop', () => {
    const h = host()
    const view = startLive(h, scene, false, () => {})!
    expect(h.querySelector('canvas')).not.toBeNull()
    expect(made[0]?.renders).toBeGreaterThan(0)
    made[0]?.loop?.()
    expect(made[0]?.loop).toBeNull()
    view.end()
  })
  it('turns without recursing under reduced motion, drawing a bounded number of times', () => {
    const view = startLive(host(), scene, false, () => {})!
    expect(() => view.turn(45)).not.toThrow()
    const gl = made[0]!
    gl.loop?.()
    expect(gl.renders).toBeLessThan(20)
    view.end()
  })
  it('spins with motion until it has nothing left to move, and not while off screen', () => {
    const view = startLive(host(), scene, true, () => {})!
    const gl = made[0]!
    expect(gl.loop).not.toBeNull()
    view.setOnScreen(false)
    expect(gl.loop).toBeNull()
    view.setOnScreen(true)
    expect(gl.loop).not.toBeNull()
    view.end()
  })
  it('keeps drawing frame after frame while a solid moves, and stops when reduced motion keeps it still', () => {
    const moving = parseScene('{"objects":[{"shape":"sphere","position":[3,0,0],"orbit":40}]}')
    if (!moving.ok) throw new Error('scene')
    const view = startLive(host(), moving.scene, true, () => {})!
    const gl = made[0]!
    for (let i = 0; i < 5; i++) gl.loop?.()
    expect(gl.loop).not.toBeNull()
    view.end()
    const still = startLive(host(), moving.scene, false, () => {})!
    made[made.length - 1]?.loop?.()
    expect(made[made.length - 1]?.loop).toBeNull()
    still.end()
  })
  it('ends once however often it is asked, returns its context and calls onEnd once', () => {
    const onEnd = vi.fn()
    const h = host()
    const view = startLive(h, scene, false, onEnd)!
    view.end()
    view.end()
    expect(onEnd).toHaveBeenCalledTimes(1)
    expect(h.querySelector('canvas')).toBeNull()
    // The context was lent back: the next view reuses it and makes no second one.
    const again = startLive(host(), scene, false, () => {})!
    expect(made).toHaveLength(1)
    again.end()
  })
  it('shows another scene on the same context, and ends when the context is lost', () => {
    const onEnd = vi.fn()
    const h = host()
    const view = startLive(h, scene, false, onEnd)!
    view.setScene(scene)
    expect(made).toHaveLength(1)
    made[0]!.domElement.dispatchEvent(new Event('webglcontextlost'))
    expect(onEnd).toHaveBeenCalledTimes(1)
    expect(made[0]?.disposed).toBe(true)
    const next = startLive(host(), scene, false, () => {})!
    expect(made).toHaveLength(2)
    next.end()
  })
  it('keeps the context when it goes off screen, until another view needs it', () => {
    const first = startLive(host(), scene, false, () => {})!
    const second = startLive(host(), scene, false, () => {})!
    const onEnd = vi.fn()
    const third = startLive(host(), scene, false, () => {})
    expect(third).toBeNull()
    first.setOnScreen(false)
    const fourth = startLive(host(), scene, false, onEnd)
    expect(fourth).not.toBeNull()
    second.end()
    fourth?.end()
  })
  it('zooms within limits round the framed distance, and ignores a nonsense factor', () => {
    const view = startLive(host(), scene, false, () => {})!
    const rendered = made[0]!.renders
    for (let i = 0; i < 40; i++) view.zoom(1.25)
    for (let i = 0; i < 40; i++) view.zoom(1 / 1.25)
    expect(() => { view.zoom(0); view.zoom(-2); view.zoom(NaN) }).not.toThrow()
    made[0]!.loop?.()
    expect(made[0]!.renders).toBeGreaterThan(rendered)
    view.end()
  })
  it('lets a plain wheel go to the page with a hint, and takes Ctrl, Meta or any wheel when expanded', () => {
    const h = host()
    const hint = vi.fn()
    const reach = vi.fn()
    const view = startLive(h, scene, false, () => {}, hint)!
    const canvas = h.querySelector('canvas')!
    canvas.addEventListener('wheel', reach)
    const wheel = (init: WheelEventInit) => { const e = new WheelEvent('wheel', { bubbles: true, cancelable: true, deltaY: 100, ...init })
      // The test DOM does not carry the modifier keys over from the init, a browser does.
      Object.defineProperties(e, { ctrlKey: { value: !!init.ctrlKey }, metaKey: { value: !!init.metaKey } })
      canvas.dispatchEvent(e)
      return e
    }
    const plain = wheel({})
    expect(reach).not.toHaveBeenCalled()
    expect(plain.defaultPrevented).toBe(false)
    expect(hint).toHaveBeenCalledTimes(1)
    const ctrl = wheel({ ctrlKey: true })
    expect(reach).toHaveBeenCalledTimes(1)
    expect(ctrl.defaultPrevented).toBe(true)
    wheel({ metaKey: true })
    expect(reach).toHaveBeenCalledTimes(2)
    view.setExpanded(true)
    const open = wheel({})
    expect(reach).toHaveBeenCalledTimes(3)
    expect(open.defaultPrevented).toBe(true)
    expect(hint).toHaveBeenCalledTimes(1)
    view.end()
  })
  it('gives the touch to the page inline and to the view when expanded', () => {
    const h = host()
    const view = startLive(h, scene, false, () => {})!
    const canvas = h.querySelector('canvas')!
    expect(canvas.style.touchAction).toBe('pan-y')
    view.setExpanded(true)
    expect(canvas.style.touchAction).toBe('none')
    view.setExpanded(false)
    expect(canvas.style.touchAction).toBe('pan-y')
    view.end()
  })
  it('resets to the framed view and turns by itself again only where motion is allowed', () => {
    const moving = startLive(host(), scene, true, () => {})!
    moving.turn(90)
    made[0]!.loop?.()
    moving.reset()
    expect(made[0]!.loop).not.toBeNull()
    moving.end()
    const still = startLive(host(), scene, false, () => {})!
    still.zoom(2)
    still.reset()
    made[made.length - 1]!.loop?.()
    expect(made[made.length - 1]!.loop).toBeNull()
    still.end()
  })
  it('looks down on the framed centre, a hair off vertical, and stops turning by itself', () => {
    const view = startLive(host(), scene, true, () => {})!
    view.top()
    const camera = made[0]!.camera!
    expect(Math.abs(camera.getWorldDirection(new Vector3()).y)).toBeGreaterThan(0.999)
    expect(Number.isFinite(camera.position.x + camera.position.y + camera.position.z)).toBe(true)
    made[0]!.loop?.()
    view.end()
  })
  it('stops listening for the wheel when it ends', () => {
    const h = host()
    const hint = vi.fn()
    const view = startLive(h, scene, false, () => {}, hint)!
    view.end()
    h.dispatchEvent(new WheelEvent('wheel', { bubbles: true, cancelable: true }))
    expect(hint).not.toHaveBeenCalled()
  })
})
