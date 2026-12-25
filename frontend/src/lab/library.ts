import * as three from 'three'
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import type { LabStage, LabStageOptions } from '../types/lab'

// What the page hands the closed frame before an experiment's own script (ADR-0188): three.js as the global THREE, and a stage that takes the renderer,
// camera, lights, dragging, resizing and the loop off the script. It is built into one text (vite/frameLibrary.ts) and runs in the frame, never in this page.
// The builder is told these names (backend core/widgetsource/experiment.go); a test holds the two together.

const DEFAULT_HEIGHT = 420
const BACKGROUND = '#10141c'
const MAX_PIXEL_RATIO = 2
/** The longest step of time a frame may stand for, so that a page that was in the background does not jump. */
const MAX_STEP = 0.05
const VIEW_ANGLE = 45
/** Room left round what is in view. */
const MARGIN = 1.15
/** How long a stage goes on drawing after something happened, for what follows by itself: the view coming to rest, a change the page makes a little later. */
const AWAKE_MS = 500
/** A still stage is drawn this often all the same, for a change nothing here could see. */
const STILL_MS = 1000
const VIEW_FROM = new three.Vector3(0.45, 0.4, 1).normalize()

// three.js reads only the comma form of rgb(), and turns the space form, which the page's colours have, into white with no more than a warning. The browser
// itself turns any colour it knows into one three.js knows.
const UNREAD = '#000001'
let pen: CanvasRenderingContext2D | null = null
function plainColour(style: string): string {
  pen ??= document.createElement('canvas').getContext('2d')
  if (!pen) return style
  pen.fillStyle = UNREAD
  pen.fillStyle = style
  return pen.fillStyle === UNREAD ? style : pen.fillStyle
}
const setStyle = three.Color.prototype.setStyle
three.Color.prototype.setStyle = function (this: three.Color, style: string, space?: string) {
  return setStyle.call(this, plainColour(style), space)
}

// A stage draws only while something may have changed (ADR-0188). The page may move its scene without telling the stage, from a control, a timer or a loop of
// its own, so each of those wakes every stage; what the page does in them is not looked at.
let awakeUntil = 0
const wake = () => { awakeUntil = performance.now() + AWAKE_MS }
const nextFrame = globalThis.requestAnimationFrame?.bind(globalThis)
function watchPage() {
  for (const name of ['pointerdown', 'pointermove', 'pointerup', 'wheel', 'click', 'input', 'change', 'keydown']) window.addEventListener(name, wake, { capture: true, passive: true })
  window.requestAnimationFrame = (step) => nextFrame((now) => { wake(); step(now) })
  for (const name of ['setTimeout', 'setInterval'] as const) {
    const start = window[name].bind(window) as (run: () => void, ms?: number) => number
    const watched = (run: TimerHandler, ms?: number, ...given: unknown[]) => start(() => {
      wake()
      if (typeof run === 'function') run(...given)
      else (0, eval)(run)
    }, ms)
    Object.assign(window, { [name]: watched })
  }
}
let watching = false

function stage3d(host: Element, options: LabStageOptions = {}): LabStage {
  if (!watching) {
    watching = true
    watchPage()
  }
  wake()
  const height = options.height || DEFAULT_HEIGHT
  const canvas = document.createElement('canvas')
  canvas.style.cssText = `display:block;width:100%;height:${height}px`
  host.appendChild(canvas)
  const renderer = new three.WebGLRenderer({ canvas, antialias: true })
  renderer.setPixelRatio(Math.min(MAX_PIXEL_RATIO, window.devicePixelRatio || 1))
  const scene = new three.Scene()
  scene.background = new three.Color(options.background || BACKGROUND)
  const camera = new three.PerspectiveCamera(VIEW_ANGLE, 1, 0.01, 5000)
  const controls = new OrbitControls(camera, canvas)
  controls.enableDamping = true
  const sun = new three.DirectionalLight('#ffffff', 2.5)
  sun.position.set(4, 6, 5)
  scene.add(new three.HemisphereLight('#ffffff', '#445566', 1.5), sun)

  const steps: ((dt: number, time: number) => void)[] = []
  const stage: LabStage = {
    scene, camera, controls, paused: false,
    onFrame: (step) => { steps.push(step) },
    fit() {
      const ball = new three.Box3().setFromObject(scene).getBoundingSphere(new three.Sphere())
      if (!(ball.radius > 0)) return
      const away = (MARGIN * ball.radius) / Math.sin(three.MathUtils.degToRad(VIEW_ANGLE / 2)) / Math.min(1, camera.aspect)
      camera.position.copy(ball.center).addScaledVector(VIEW_FROM, away)
      controls.target.copy(ball.center)
      controls.update()
    },
  }

  let fitted = false
  const size = () => {
    const width = canvas.clientWidth || host.clientWidth || height
    renderer.setSize(width, height, false)
    camera.aspect = width / height
    camera.updateProjectionMatrix()
    // A new size empties the canvas after this frame's own drawing: drawn again at once, or the stage blinks while a window is resized.
    if (fitted) renderer.render(scene, camera)
  }
  new ResizeObserver(size).observe(canvas)
  size()

  controls.addEventListener('change', wake)

  let last = 0
  let drawn = 0
  let time = 0
  const tick = (now: number) => {
    const dt = Math.min(MAX_STEP, (now - last) / 1000 || 0)
    last = now
    if (!fitted) {
      fitted = true
      stage.fit()
    }
    if (!stage.paused) {
      time += dt
      for (const step of steps) step(dt, time)
    }
    controls.update()
    const moving = !stage.paused && steps.length > 0
    if (moving || now < awakeUntil || now - drawn >= STILL_MS) {
      drawn = now
      renderer.render(scene, camera)
    }
    nextFrame(tick)
  }
  nextFrame(tick)
  return stage
}

Object.assign(globalThis, { THREE: { ...three, OrbitControls }, stage3d })
