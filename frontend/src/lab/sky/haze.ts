import { type Color, Fog, type Object3D, type Scene, Vector3 } from 'three'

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
