import { Color, Fog, type Object3D, type Scene, Vector3 } from 'three'
import type { LabSceneShares } from '../../types/lab'

/** What the distance of a scene fades into: the horizon of its sky, or the page's own background where it has none, against which pale haze stood as a wall. */
export const distanceOf = (scene: Scene): Color | null => (scene.userData as LabSceneShares).air?.horizon ?? (scene.background instanceof Color ? scene.background : null)

/** Haze that goes by where the camera stands: fixed to the size of the scene, it hid the whole of it from a camera that stood far off. It begins `clear` beyond
 * the middle and is whole `fades` beyond it. A page's own fog is left alone. */
export function hazeOver(scene: Scene, root: Object3D, color: Color, clear: number, fades: number) {
  const fog = new Fog(color, clear, fades)
  // The very colour of the sky, not a copy: when the sky changes, the haze does.
  fog.color = color
  scene.fog = fog
  const [eye, middle] = [new Vector3(), new Vector3()]
  const before = scene.onBeforeRender
  scene.onBeforeRender = function (...drawn) {
    before.apply(this, drawn)
    const away = eye.setFromMatrixPosition(drawn[2].matrixWorld).distanceTo(middle.setFromMatrixPosition(root.matrixWorld))
    // A great blast is seen from far off, through more air than usual (strike.ts).
    const wider = (scene.userData.seesFar as number | undefined) ?? 1
    fog.near = Math.max(0, away + clear * wider)
    fog.far = Math.max(fog.near, away) + fades * wider
  }
}

/** Takes the haze's colour from the scene once it is all there: a page may make its sky after its city. Another fog that it set meanwhile is left alone. */
export function settleHaze(scene: Scene) {
  const fog = scene.fog
  const before = scene.onBeforeRender
  let settled = false
  scene.onBeforeRender = function (...drawn) {
    before.apply(this, drawn)
    if (settled) return
    settled = true
    if (fog && scene.fog === fog) fog.color = distanceOf(scene) ?? fog.color
  }
}
