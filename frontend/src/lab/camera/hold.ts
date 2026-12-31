import type { PerspectiveCamera, Vector3 } from 'three'

// What the one who looks may hold still (stageView.ts, "Hold"): no flight, shake or step of the page moves the view. A page writes its own steps and may put the
// camera anywhere in them, so the view is put back after each, whatever moved it. The owner's own drags, keys and tools act between the steps and stay.

export function holding(camera: PerspectiveCamera, target: Vector3, held: boolean, run: () => void) {
  if (!held) return run()
  const [place, turn, at, zoom, fov] = [camera.position.clone(), camera.quaternion.clone(), target.clone(), camera.zoom, camera.fov]
  run()
  camera.position.copy(place)
  camera.quaternion.copy(turn)
  target.copy(at)
  if (camera.zoom === zoom && camera.fov === fov) return
  camera.zoom = zoom
  camera.fov = fov
  camera.updateProjectionMatrix()
}

type Kept = (run: () => void) => void
/** Joins a stage's view to what keeps the held views while the page's own code runs outside a step (an input moved or pressed, a restart). */
export function keepWhileRun(keep: Kept) {
  const g = globalThis as { labHold?: Kept }
  const before = g.labHold ?? ((run) => run())
  g.labHold = (run) => before(() => keep(run))
}
