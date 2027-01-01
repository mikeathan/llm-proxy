import { Color, Mesh, PMREMGenerator, Scene, ShaderMaterial, type SphereGeometry, type Vector3, type WebGLRenderer } from 'three'
import type { LabSceneShares, LabStage } from '../../types/lab'
import { liftOf } from '../stage/tones'

// The light of the sky (ADR-0195). What stands in the open is lit from above by the sky of its own scene, and shines with it, in place of the light of a room.
// The sun is left out: it is a light by itself, and would be counted twice.

/** The picture of the sky seen from the ground is this strong a light, next to that of the room a stage begins with. */
const STRONG = 3.3
/** So much of the sun's light a ground throws back. Under a black sky it is all the light there is from below: without it metal on the moon was black all over. */
const GROUND = 0.25
const WHITE = new Color(1, 1, 1)
/** While a sky changes its light follows this often, in seconds. */
const FOLLOWS_S = 0.4

export function lightBySky(stage: LabStage, sky: ShaderMaterial, shape: SphereGeometry) {
  const renderer = stage.renderer as WebGLRenderer | undefined
  // A page that lights its scene itself is left alone.
  if (!renderer || !stage.scene.environment) return { follow: (_dt: number, _last: boolean) => {} }
  const alone = new Scene()
  const ground = new Color(0, 0, 0)
  const material = new ShaderMaterial({ vertexShader: sky.vertexShader, fragmentShader: sky.fragmentShader, side: sky.side, depthWrite: false, uniforms: { ...sky.uniforms, disc: { value: 0 }, ground: { value: ground } } })
  const mesh = new Mesh(shape, material)
  mesh.frustumCulled = false
  alone.add(mesh)
  const shares = stage.scene.userData as LabSceneShares
  // A second sky takes the place of the first, and is no second light.
  const own = (stage.scene.userData.skyOwn ??= stage.scene.environmentIntensity * STRONG) as number
  const strength = () => {
    const strong = (stage.scene.environmentIntensity = own * liftOf((sky.uniforms.horizon?.value as Color | undefined) ?? WHITE))
    const { sun } = stage
    const high = Math.max(0, (sky.uniforms.sun?.value as Vector3 | undefined)?.y ?? 0)
    // As bright in the picture of the sky as it is in the scene, where that picture is so many times as strong.
    if (sun && strong > 0) ground.copy(sun.color).multiplyScalar((GROUND * sun.intensity * high) / Math.PI / strong)
  }
  // Kept while the sky changes: a new one makes its shaders anew.
  let generator: PMREMGenerator | null = null
  const make = (last: boolean) => {
    generator ??= new PMREMGenerator(renderer)
    const next = generator.fromScene(alone, 0.02, 0.1, 100)
    if (last) { generator.dispose(); generator = null }
    stage.scene.environment = next.texture
    shares.skyLight?.dispose()
    shares.skyLight = next
  }
  strength()
  make(true)
  let since = 0
  return {
    follow(dt: number, last: boolean) {
      // A page that lights itself has had it taken away since (stageLight.ts).
      if (!stage.scene.environment) return
      since += dt
      if (!last && since < FOLLOWS_S) return
      since = 0
      strength()
      make(last)
    },
  }
}
