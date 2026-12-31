import { AdditiveBlending, BackSide, BufferAttribute, BufferGeometry, Color, type ColorRepresentation, DoubleSide, Group, Mesh, MeshStandardMaterial, PlaneGeometry, Points, RingGeometry, ShaderMaterial, SphereGeometry, Vector3, type WebGLRenderer } from 'three'
import type { LabLamp as Lamp, LabRingLook, LabWorldLook } from '../../types/lab/space'
import { groundOf, milkyWay } from './bake'
import { impactUniforms } from './impacts'
import { AIR_FRAGMENT, AIR_VERTEX, FAR_FRAGMENT, FAR_VERTEX, HALO_FRAGMENT, HALO_VERTEX, RING_FRAGMENT, RING_VERTEX, STAR_FRAGMENT, STAR_VERTEX, SUN_FRAGMENT, SUN_VERTEX, IMPACT_COLOUR, IMPACT_GLOW, IMPACT_PARS, IMPACT_VERTEX } from './shaders'

// The shapes of space: a world with its clouds, air and rings, a sun, and the stars far off.

const BALL = new SphereGeometry(1, 96, 64)
const CLOUDS_AT = 1.012
const AIR = 0.05
const HALO = 5
const STARS = 5200
const FAR_STARS = 0.55
/** The colours of stars from cool to hot. */
const TINTS = ['#ffb98a', '#ffdcb8', '#fff4e6', '#e6edff', '#b8ccff'] as const
const POLE = new Vector3(0.42, 0.72, 0.55).normalize()
const RELIEF = 2.2

const additive = { transparent: true, depthWrite: false, blending: AdditiveBlending } as const
/** What is only light round a body: it casts no shadow, is not framed, and keeps its look in low poly. */
const lightOnly = (mesh: Mesh, name: string) => {
  mesh.name = name
  mesh.userData = { backdrop: true, shadowed: true, low: () => {} }
  return mesh
}

/** The middle of a body follows it by itself, also when the page moves what holds it. */
function followed(mesh: Mesh, radius: number) {
  const { middle, radius: wide } = (mesh.material as ShaderMaterial).uniforms as { middle: { value: Vector3 }; radius: { value: number } }
  mesh.onBeforeRender = () => {
    const body = mesh.parent!
    body.getWorldPosition(middle.value)
    wide.value = radius * body.matrixWorld.getMaxScaleOnAxis()
    ;(mesh.material as ShaderMaterial).uniformsNeedUpdate = true
  }
}

function airOf(radius: number, high: number, color: ColorRepresentation, lamp: Lamp) {
  const top = 1 + high
  const mesh = lightOnly(new Mesh(BALL, new ShaderMaterial({ vertexShader: AIR_VERTEX, fragmentShader: AIR_FRAGMENT, ...additive, toneMapped: false, uniforms: { tint: { value: new Color(color) }, lamp, middle: { value: new Vector3() }, radius: { value: radius }, top: { value: top } } })), 'air')
  mesh.scale.setScalar(radius * top)
  mesh.renderOrder = 2
  followed(mesh, radius)
  return mesh
}

export function ringsOf(radius: number, look: LabRingLook, lamp: Lamp) {
  const material = new ShaderMaterial({
    vertexShader: RING_VERTEX, fragmentShader: RING_FRAGMENT, transparent: true, depthWrite: false, side: DoubleSide,
    uniforms: { tint: { value: new Color(look.color) }, lamp, middle: { value: new Vector3() }, axis: { value: new Vector3(0, 1, 0) }, radius: { value: radius }, from: { value: look.from }, to: { value: look.to }, thin: { value: look.kind === 'thin' ? 1 : 0 } },
  })
  const mesh = new Mesh(new RingGeometry(look.from, look.to, 160, 1).rotateX(-Math.PI / 2), material)
  mesh.name = 'rings'
  mesh.userData = { shadowed: true, low: () => {} }
  mesh.scale.setScalar(radius)
  mesh.renderOrder = 1
  followed(mesh, radius)
  const follow = mesh.onBeforeRender
  mesh.onBeforeRender = (...drawn) => {
    follow.apply(mesh, drawn)
    ;(material.uniforms.axis!.value as Vector3).setFromMatrixColumn(mesh.matrixWorld, 1).normalize()
  }
  return mesh
}

/** The ball, and in the group that leans with it what does not turn with its day. */
export function worldOf(renderer: WebGLRenderer | undefined, radius: number, look: LabWorldLook, lamp: Lamp, seed: number) {
  const { colours, relief, clouds } = groundOf(renderer, look, seed)
  const hot = look.ground === 'lava'
  const material = new MeshStandardMaterial({ map: colours, bumpMap: relief, bumpScale: RELIEF * (look.relief ?? 0), roughnessMap: relief, roughness: relief ? 1 : 0.9, metalness: 0, ...(colours ? {} : { color: look.colors[1] }) })
  if (hot && relief) Object.assign(material, { emissive: new Color(look.colors[2]), emissiveMap: colours, emissiveIntensity: 1.6 })
  const struck = impactUniforms()
  material.onBeforeCompile = (shader) => {
    Object.assign(shader.uniforms, struck)
    shader.vertexShader = shader.vertexShader.replace('#include <common>', `#include <common>\n${IMPACT_VERTEX}`).replace('#include <begin_vertex>', '#include <begin_vertex>\nvStruck = position;')
    shader.fragmentShader = shader.fragmentShader.replace('#include <common>', `#include <common>\n${IMPACT_PARS}`).replace('#include <map_fragment>', `#include <map_fragment>\n${IMPACT_COLOUR}`)
      .replace('#include <emissivemap_fragment>', `#include <emissivemap_fragment>\n${IMPACT_GLOW}`)
  }
  const ball = new Mesh(BALL, material)
  ball.name = 'ball'
  // Worlds are drawn far too near each other to throw their shadows: each cut a piece out of the next.
  ball.userData.shadowed = true
  ball.scale.setScalar(radius)
  const leaning = new Group()
  leaning.add(ball)
  let veil: Mesh | null = null
  if (clouds) {
    veil = new Mesh(BALL, new MeshStandardMaterial({ color: '#ffffff', alphaMap: clouds, transparent: true, depthWrite: false, roughness: 1 }))
    veil.name = 'clouds'
    veil.userData.shadowed = true
    veil.scale.setScalar(radius * CLOUDS_AT)
    leaning.add(veil)
  }
  if (look.air) leaning.add(airOf(radius, look.high ?? AIR, look.air, lamp))
  if (look.rings) leaning.add(ringsOf(radius, look.rings, lamp))
  return { ball, leaning, veil, struck }
}

export function sunBall(radius: number, color: ColorRepresentation) {
  const time = { value: 0 }
  const tint = { value: new Color(color) }
  const ball = new Mesh(BALL, new ShaderMaterial({ vertexShader: SUN_VERTEX, fragmentShader: SUN_FRAGMENT, uniforms: { tint, time } }))
  ball.name = 'ball'
  ball.scale.setScalar(radius)
  const halo = lightOnly(new Mesh(new PlaneGeometry(1, 1), new ShaderMaterial({ vertexShader: HALO_VERTEX, fragmentShader: HALO_FRAGMENT, ...additive, toneMapped: false, uniforms: { tint, wide: { value: radius * HALO }, inner: { value: 2 / HALO } } })), 'halo')
  halo.frustumCulled = false
  halo.renderOrder = 2
  return { ball, halo, time }
}

/** Points on a ball round all, more of them near the band of the Milky Way. */
export function starField(renderer: WebGLRenderer | undefined, many: number, band: number) {
  const made: (Points | Mesh)[] = []
  const n = Math.round(STARS * many)
  if (n > 0) {
    const [places, looks] = [new Float32Array(n * 3), new Float32Array(n * 4)]
    const [p, c] = [new Vector3(), new Color()]
    for (let i = 0; i < n; i++) {
      p.randomDirection()
      if (Math.random() < FAR_STARS) p.addScaledVector(POLE, -p.dot(POLE) * (0.6 + 0.4 * Math.random())).normalize()
      places.set(p.toArray(), i * 3)
      c.set(TINTS[Math.floor(Math.random() * TINTS.length)]!)
      looks.set([c.r, c.g, c.b, Math.random() ** 7], i * 4)
    }
    const geometry = new BufferGeometry()
    geometry.setAttribute('position', new BufferAttribute(places, 3))
    geometry.setAttribute('look', new BufferAttribute(looks, 4))
    made.push(new Points(geometry, new ShaderMaterial({ vertexShader: STAR_VERTEX, fragmentShader: STAR_FRAGMENT, ...additive, toneMapped: false, uniforms: { ratio: { value: Math.min(2, globalThis.devicePixelRatio || 1) } } })))
  }
  if (band > 0 && renderer) made.push(new Mesh(BALL, new ShaderMaterial({ vertexShader: FAR_VERTEX, fragmentShader: FAR_FRAGMENT, side: BackSide, ...additive, toneMapped: false, uniforms: { band: { value: milkyWay(renderer) }, strong: { value: band } } })))
  for (const o of made) {
    o.name = 'stars'
    o.frustumCulled = false
    o.renderOrder = -2
    o.userData = { backdrop: true, shadowed: true, low: () => {} }
  }
  return made
}
