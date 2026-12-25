import { AxesHelper, GridHelper, type Material, type Mesh, type Object3D } from 'three'
import type { LabStage } from '../types/lab'

// The switches on the picture of a stage: what the one who looks at it may turn on and off, whatever the experiment itself offers. They are folded away behind
// one button. The page's own styles for buttons apply, since they stand in the experiment's page.

const LINES = 20
const SWITCHES = 'View'

const button = (text: string, title: string) => {
  const b = document.createElement('button')
  b.type = 'button'
  b.textContent = text
  b.title = title
  return b
}

interface Doing {
  /** How large what is shown is, asked when a helper is first wanted. */
  size: () => number
  /** Puts the view back as the picture opened. */
  reset: () => void
  wake: () => void
}

/** Puts the switches over the canvas. */
export function addViewSwitches(box: HTMLElement, stage: LabStage, { size, reset, wake }: Doing): void {
  const bar = document.createElement('div')
  bar.className = 'row'
  bar.style.cssText = 'position:absolute;top:8px;right:8px;justify-content:flex-end;max-width:calc(100% - 16px)'
  const list = document.createElement('div')
  list.className = 'row'
  list.setAttribute('role', 'group')
  list.setAttribute('aria-label', 'View')
  list.hidden = true
  list.style.display = 'none'
  const open = button(SWITCHES, 'Show or hide the view switches')
  open.setAttribute('aria-expanded', 'false')
  open.addEventListener('click', () => {
    list.hidden = !list.hidden
    list.style.display = list.hidden ? 'none' : ''
    open.setAttribute('aria-expanded', String(!list.hidden))
  })

  const toggle = (text: string, title: string, on: boolean, set: (on: boolean) => void) => {
    const b = button(text, title)
    const mark = () => {
      b.setAttribute('aria-pressed', String(on))
      b.className = on ? 'primary' : ''
    }
    mark()
    b.addEventListener('click', () => {
      on = !on
      mark()
      set(on)
      wake()
    })
    list.append(b)
  }
  // Made when first asked for: most pictures never show them.
  const helper = (make: () => Object3D) => {
    let made: Object3D | null = null
    return (on: boolean) => {
      if (!made) {
        made = make()
        made.userData.backdrop = true
        stage.scene.add(made)
      }
      made.visible = on
    }
  }
  toggle('Move', 'Drag to turn, scroll to zoom, right drag to shift', true, (on) => { stage.controls.enabled = on })
  toggle('Axes', 'x is red, y (up) is green, z is blue', false, helper(() => new AxesHelper(size())))
  toggle('Grid', 'A grid on the ground, y = 0', false, helper(() => new GridHelper(size() * 2, LINES)))
  const plain = new Set<Material & { wireframe: boolean }>()
  toggle('Wireframe', 'Show how the shapes are built', false, (on) => {
    if (!on) {
      for (const m of plain) m.wireframe = false
      return plain.clear()
    }
    stage.scene.traverse((o) => {
      if (o.userData.backdrop) return
      for (const m of [(o as Mesh).material ?? []].flat() as (Material & { wireframe: boolean })[]) {
        if (m.wireframe !== false) continue
        m.wireframe = true
        plain.add(m)
      }
    })
  })
  const { sun } = stage
  if (sun) toggle('Shadows', 'Shadows of the main light', true, (on) => { sun.castShadow = on })
  const back = button('Reset view', 'Back to how it opened')
  back.addEventListener('click', () => { reset(); wake() })
  list.append(back)
  bar.append(list, open)
  box.append(bar)
}
