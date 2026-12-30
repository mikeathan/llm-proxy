import type { PerspectiveCamera, Vector3 } from 'three'
import type { SceneRig } from '../../types/canvas'

// A picture that stands still is looked at longest, so it gets what a moving one cannot afford (ADR-0207): all the pixels of the screen, and where that is
// quick, a shade where things meet.

/** How long nothing has to have moved. */
const REST_MS = 300
/** A shaded picture that takes longer than this would be felt at every look, and is given up. */
const SHADE_MS = 50

/** Told of each frame whether a step ran in it: says whether the stage rests, and whether the camera moved since the frame before. */
export function restOf(camera: PerspectiveCamera, target: Vector3) {
  let seen: number[] = []
  let since = Infinity
  return (now: number, moving: boolean): { rests: boolean; turned: boolean } => {
    const at = [...camera.position.toArray(), ...camera.quaternion.toArray(), ...target.toArray(), camera.zoom]
    const turned = seen.length > 0 && at.some((v, i) => Math.abs(v - seen[i]!) > 1e-5)
    if (moving || turned || !seen.length) since = now
    seen = at
    return { rests: now - since >= REST_MS, turned }
  }
}

/** Lays the shade on the picture, and says whether it did: not where it cannot be made, nor where it was slow once. `finish` waits for the graphics card. */
export function shaderOf(make: () => SceneRig | null, clock: () => number, finish: () => void) {
  let rig: SceneRig | null = null
  let sized = ''
  let given = false
  /** `picture` draws it without the shade: the shade lies over it, and one that was only made ready must not stay there twice. */
  return (width: number, height: number, picture: () => void = () => {}): boolean => {
    if (given) return false
    const fresh = !rig
    rig ??= make()
    if (!rig) { given = true; return false }
    const size = `${width}/${height}`
    const resized = !fresh && size !== sized
    if (resized) rig.resize(width, height)
    sized = size
    if (!fresh && !resized) { rig.render(); return true }
    // The first draw makes its shaders: that is not what a look costs.
    if (fresh) { rig.render(); finish(); picture() }
    const from = clock()
    rig.render()
    finish()
    if (clock() - from > SHADE_MS) {
      rig.dispose()
      rig = null
      given = true
      // Its shade is on the screen: the picture is drawn again without it.
      picture()
      return false
    }
    return true
  }
}
