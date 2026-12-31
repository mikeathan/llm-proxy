import { CanvasTexture, Color, LinearFilter, LinearMipmapLinearFilter, Mesh, OrthographicCamera, PlaneGeometry, RepeatWrapping, Scene, ShaderMaterial, SRGBColorSpace, type Texture, type WebGLRenderer, WebGLRenderTarget } from 'three'
import { WORLD_LAND_PATH } from '../../constants/worldLand'
import type { LabWorldLook } from '../../types/lab/space'
import { isSmall } from '../small'
import { BAKE_FRAGMENT, BAKE_VERTEX, BAND_FRAGMENT } from './shaders'

// The ground of each world as pictures, drawn once by the graphics card when it is made: in numbers they took a second for ten worlds.

const GROUNDS = ['rocky', 'gas', 'earth', 'ocean', 'lava'] as const
const WIDE = { full: 1024, few: 512 }
const MASK = 2048
const PARTS = { colours: 0, relief: 1, clouds: 2 } as const

/** The land of the Earth, white on black, all the way round. */
let outline: Texture | null | undefined
function landOfEarth(): Texture | null {
  if (outline !== undefined) return outline
  const canvas = globalThis.document?.createElement('canvas')
  const pen = canvas?.getContext?.('2d')
  if (!pen || !globalThis.Path2D) return (outline = null)
  canvas.width = MASK
  canvas.height = MASK / 2
  pen.fillStyle = '#000'
  pen.fillRect(0, 0, MASK, MASK / 2)
  pen.fillStyle = '#fff'
  const land = new Path2D(WORLD_LAND_PATH)
  const scale = MASK / 360
  // Its rings go on past the edge, where they come in again on the other side.
  for (const by of [-360, 0, 360]) {
    pen.setTransform(scale, 0, 0, scale, by * scale, 0)
    pen.fill(land)
  }
  outline = new CanvasTexture(canvas)
  outline.wrapS = RepeatWrapping
  return outline
}

function picture(renderer: WebGLRenderer, wide: number, material: ShaderMaterial, coloured: boolean): Texture {
  const target = new WebGLRenderTarget(wide, wide / 2, { depthBuffer: false, generateMipmaps: true, minFilter: LinearMipmapLinearFilter, magFilter: LinearFilter, wrapS: RepeatWrapping, ...(coloured ? { colorSpace: SRGBColorSpace } : {}) })
  target.texture.anisotropy = 4
  const scene = new Scene()
  const sheet = new Mesh(new PlaneGeometry(2, 2), material)
  sheet.frustumCulled = false
  scene.add(sheet)
  const was = renderer.getRenderTarget()
  renderer.setRenderTarget(target)
  renderer.render(scene, new OrthographicCamera())
  renderer.setRenderTarget(was)
  sheet.geometry.dispose()
  material.dispose()
  return target.texture
}

const wideOf = () => (isSmall() ? WIDE.few : WIDE.full)
export function groundOf(renderer: WebGLRenderer | undefined, look: LabWorldLook, seed: number): { colours: Texture | null; relief: Texture | null; clouds: Texture | null } {
  if (!renderer) return { colours: null, relief: null, clouds: null }
  const land = look.ground === 'earth' ? landOfEarth() : null
  const colors = look.colors.map((c) => new Color(c))
  const part = (name: keyof typeof PARTS) => picture(renderer, wideOf(), new ShaderMaterial({
    vertexShader: BAKE_VERTEX, fragmentShader: BAKE_FRAGMENT, depthTest: false, depthWrite: false, toneMapped: false,
    uniforms: {
      ...Object.fromEntries(colors.map((value, i) => [`c${i}`, { value }])), ground: { value: GROUNDS.indexOf(look.ground) }, part: { value: PARTS[name] }, storm: { value: new Color(look.storm ?? '#000') }, stormy: { value: look.storm ? 1 : 0 },
      relief: { value: look.relief ?? 0.5 }, craters: { value: look.craters ?? 0 }, ice: { value: look.ice ?? 0 }, bands: { value: look.bands ?? 6 }, curls: { value: look.curls ?? 0.5 }, clouds: { value: look.clouds ?? 0 },
      seed: { value: seed }, land: { value: land }, mapped: { value: land ? 1 : 0 },
    },
  }), name === 'colours')
  return { colours: part('colours'), relief: look.ground === 'gas' ? null : part('relief'), clouds: look.clouds ? part('clouds') : null }
}

export const milkyWay = (renderer: WebGLRenderer) => picture(renderer, wideOf(), new ShaderMaterial({ vertexShader: BAKE_VERTEX, fragmentShader: BAND_FRAGMENT, depthTest: false, depthWrite: false, toneMapped: false }), true)
