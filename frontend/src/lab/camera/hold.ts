import type { PerspectiveCamera, Vector3 } from 'three'

// What the one who looks may hold still (stageView.ts, "Hold"): no flight, shake or step of the page moves the view. A page writes its own steps and may put the
// camera anywhere in them, so the view is put back after each, whatever moved it. The owner's own drags, keys and tools act between the steps and stay.

/** Says whether what ran moved a held view. */
export function holding(camera: PerspectiveCamera, target: Vector3, held: boolean, run: () => void): boolean {
  if (!held) {
    run()
    return false
  }
  const [place, turn, at, zoom, fov] = [camera.position.clone(), camera.quaternion.clone(), target.clone(), camera.zoom, camera.fov]
  run()
  const moved = !camera.position.equals(place) || !camera.quaternion.equals(turn) || !target.equals(at) || camera.zoom !== zoom || camera.fov !== fov
  camera.position.copy(place)
  camera.quaternion.copy(turn)
  target.copy(at)
  if (camera.zoom === zoom && camera.fov === fov) return moved
  camera.zoom = zoom
  camera.fov = fov
  camera.updateProjectionMatrix()
  return moved
}

/** Whether the scene may move the camera by itself: not until the owner lets it, with the switch the page round the frame shows once the scene has tried.
 * What the owner takes among an experiment's choices and buttons (a view, a place) may move it all the same, where the page's code for it does so. `stop` ends a flight that is on its way. */
export function sceneCameraOf(stop: () => void, say: (message: object) => void = (message) => window.parent.postMessage(message, '*'), resume: () => void = () => {}) {
  let [may, told, asked] = [false, false, false]
  window.addEventListener('message', (e: MessageEvent) => {
    if (e.source !== window.parent || e.data?.type !== 'lab-camera') return
    const was = may
    may = e.data.follow === true
    if (!may) stop()
    else if (!was) resume()
  })
  return {
    get stays() { return !may && !asked },
    /** Whether what runs now is what the owner chose. */
    get asking() { return asked },
    /** A move was kept off. */
    tried() {
      if (told) return
      told = true
      say({ type: 'lab-camera' })
    },
    asked(run: () => void) {
      const was = asked
      asked = true
      try { run() } finally { asked = was }
    },
    /** A move the scene makes of itself while such an input runs: the owner who sets off a blast has not asked for another view. */
    byItself(run: () => void) {
      const was = asked
      asked = false
      try { run() } finally { asked = was }
    },
  }
}

type Kept = (run: () => void, asked?: boolean) => void
/** Joins a stage's view to what keeps the held views while the page's own code runs outside a step (an input moved or pressed, a restart). */
export function keepWhileRun(keep: Kept) {
  const g = globalThis as { labHold?: Kept }
  const before = g.labHold ?? ((run) => run())
  g.labHold = (run, asked) => before(() => keep(run, asked), asked)
}
