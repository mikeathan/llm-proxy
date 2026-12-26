import { Mesh, PMREMGenerator, Scene, ShaderMaterial, type SphereGeometry, type WebGLRenderer, type WebGLRenderTarget } from 'three'
import type { LabStage } from '../types/lab'

// The light of the sky (ADR-0194). What stands in the open is lit from above by the sky of its own scene, and shines with it, in place of the light of a room.
// The sun is left out: it is a light by itself, and would be counted twice.

/** The picture of the sky seen from the ground is this strong a light, next to that of the room a stage begins with. */
const STRONG = 3.3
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
  let made: WebGLRenderTarget | null = null
  const make = () => {
    const generator = new PMREMGenerator(renderer)
    const next = generator.fromScene(alone, 0.02, 0.1, 100)
    generator.dispose()
    stage.scene.environment = next.texture
    made?.dispose()
    made = next
  }
  make()
  stage.scene.environmentIntensity *= STRONG
  let since = 0
  return {
    follow(dt: number, last: boolean) {
      since += dt
      if (!last && since < FOLLOWS_S) return
      since = 0
      make()
    },
  }
}
