import { Color, Mesh, PMREMGenerator, Scene, ShaderMaterial, type SphereGeometry, type WebGLRenderer } from 'three'
import type { LabSceneShares, LabStage } from '../../types/lab'
import { liftOf } from '../stage/tones'

// The light of the sky (ADR-0195). What stands in the open is lit from above by the sky of its own scene, and shines with it, in place of the light of a room.
// The sun is left out: it is a light by itself, and would be counted twice.

/** The picture of the sky seen from the ground is this strong a light, next to that of the room a stage begins with. */
const STRONG = 3.3
const WHITE = new Color(1, 1, 1)
/** While a sky changes its light follows this often, in seconds. */
const FOLLOWS_S = 0.4

export function lightBySky(stage: LabStage, sky: ShaderMaterial, shape: SphereGeometry) {
  const renderer = stage.renderer as WebGLRenderer | undefined
  // A page that lights its scene itself is left alone.
  if (!renderer || !stage.scene.environment) return { follow: (_dt: number, _last: boolean) => {} }
  const alone = new Scene()
  const material = new ShaderMaterial({ vertexShader: sky.vertexShader, fragmentShader: sky.fragmentShader, side: sky.side, depthWrite: false, uniforms: { ...sky.uniforms, disc: { value: 0 } } })
  const mesh = new Mesh(shape, material)
  mesh.frustumCulled = false
  alone.add(mesh)
  const shares = stage.scene.userData as LabSceneShares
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
  // A second sky takes the place of the first, and is no second light.
  const own = (stage.scene.userData.skyOwn ??= stage.scene.environmentIntensity * STRONG) as number
  const strength = () => { stage.scene.environmentIntensity = own * liftOf((sky.uniforms.horizon?.value as Color | undefined) ?? WHITE) }
  make(true)
  strength()
  let since = 0
  return {
    follow(dt: number, last: boolean) {
      // A page that lights itself has had it taken away since (stageLight.ts).
      if (!stage.scene.environment) return
      since += dt
      if (!last && since < FOLLOWS_S) return
      since = 0
      make(last)
      strength()
    },
  }
}
