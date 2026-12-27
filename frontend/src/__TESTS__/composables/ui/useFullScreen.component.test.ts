import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref, shallowRef } from 'vue'
import { mount } from '@vue/test-utils'
import { useFullScreen } from '../../../composables/ui/useFullScreen'
import type { FullLayout } from '../../../types/ui'

let sized: ((entries: object[]) => void) | undefined
let shown: Element | null = null
beforeEach(() => {
  vi.stubGlobal('ResizeObserver', class { constructor(run: typeof sized) { sized = run } observe() {} disconnect() {} })
  Object.defineProperty(document, 'fullscreenElement', { get: () => shown, configurable: true })
})
afterEach(() => { vi.unstubAllGlobals(); shown = null })

/** An element of so many pixels, taken to a screen of 1440 by 800. */
async function fill(layout: FullLayout, width: number, height: number) {
  const [root, stage] = [document.createElement('div'), document.createElement('div')]
  Object.defineProperty(stage, 'clientWidth', { value: width })
  Object.assign(root, { requestFullscreen: async () => { shown = root; document.dispatchEvent(new Event('fullscreenchange')) } })
  let view!: ReturnType<typeof useFullScreen>
  const w = mount({ setup() { view = useFullScreen(shallowRef(root), shallowRef(stage), ref(height), () => layout); return () => null } })
  await view.enter()
  await nextTick()
  sized!([{ contentRect: { width: 1440, height: 800 } }])
  const seen = { width: view.width.value, tall: view.tall.value, scale: view.scale.value, on: view.width.value * view.scale.value }
  w.unmount()
  return seen
}

describe('useFullScreen', () => {
  it('draws a card larger, all of it in view', async () => {
    expect(await fill('card', 860, 400)).toEqual({ width: 520, tall: 400, scale: 2, on: 1040 })
  })
  it('gives a picture that can be of any size the whole screen', async () => {
    expect(await fill('room', 860, 1300)).toEqual({ width: 1440, tall: 800, scale: 1, on: 1440 })
  })
  it('never draws a page smaller than it was: what is taller scrolls in it', async () => {
    expect(await fill('page', 860, 1300)).toEqual({ width: 860, tall: 800, scale: 1, on: 860 })
    const wide = await fill('page', 860, 500)
    expect(wide.scale).toBeCloseTo(1.6)
    expect(wide.tall).toBe(500)
  })
})
