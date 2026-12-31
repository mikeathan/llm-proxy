import { fieldOf } from '../field/field'
import { solidsOf } from '../field/solids'
import { AdditiveBlending, BufferAttribute, BufferGeometry, Color, DoubleSide, DynamicDrawUsage, Mesh, PointLight, ShaderMaterial, Vector3 } from 'three'
import type { LabFrameClock, LabSceneShares, LabStage } from '../../types/lab'
import type { LabPoint } from '../../types/lab/physics'
import { vec } from '../vec'

// Lightning for the weather of the Lab (ADR-0202): a jagged bolt with side arms from the clouds down to what stands high, a flash that lights the scene and the
// sky (effects.ts), and an uneven time between two. It flashes at most three times a second, and once, softly, for whoever wants little motion.

const COLOR = '#c9d6ff'
/** The usual seconds between two, for little of it and for as much as there can be. */
const EVERY = { few: 22, many: 3 }
/** Never sooner after another, in seconds: what flashes more than three times a second can harm. */
const LEAST = 1.2
const LASTS = 0.75
/** When it lights up within a strike, how bright, and how fast that is gone. */
const STROKES = [[0, 1, 9], [0.36, 0.7, 7]] as const
const SOFT = [[0.12, 0.45, 5]] as const
const BRIGHT = 5
/** So high it begins, by how far off the camera stands; places it looks at before it takes the highest. */
const HIGH = 1.2
const LOOKS = 7
const [NEAREST, FARTHEST] = [0.25, 1.3]
const SPREAD = 0.55
const PARTS = 7
const ARMS = 6
/** The glow round it goes by every so many of its points: laid round each short part it stood out like hair. */
const GLOWS = 16
const CORE = 0.13
const MOST = 2 ** PARTS * (1 + 1 / GLOWS) + ARMS * 2 ** (PARTS - 2)
const JAGGED = 0.17
const WIDE = 0.02

const VERTEX = `
attribute vec3 other; attribute vec3 look; varying vec2 on; uniform float wide; varying float core;
void main() { on = look.xy; core = step(0.0, look.z); vec4 a = modelViewMatrix * vec4(position, 1.0), b = modelViewMatrix * vec4(other, 1.0);
  vec2 along = normalize((b.xy - a.xy) * look.y + vec2(1e-6)); a.xy += vec2(-along.y, along.x) * look.x * wide * abs(look.z); gl_Position = projectionMatrix * a; }`
const FRAGMENT = `
varying vec2 on; uniform vec3 tint; uniform float bright;
varying float core;
void main() { float r = abs(on.x);
  gl_FragColor = vec4((core > 0.5 ? vec3(1.0) * smoothstep(1.0, 0.4, r) * 1.5 : tint * pow(max(0.0, 1.0 - r), 2.5) * 0.3) * bright, 1.0);
  #include <colorspace_fragment>
}`

/** A line from one place to another, broken in two again and again, each time a little to the side. */
function jagged(from: Vector3, to: Vector3, parts: number): Vector3[] {
  let line = [from, to]
  for (let p = 0; p < parts; p++) {
    const next: Vector3[] = [line[0]!]
    for (let i = 1; i < line.length; i++) {
      const [a, b] = [line[i - 1]!, line[i]!]
      const off = a.distanceTo(b) * JAGGED
      next.push(new Vector3((a.x + b.x) / 2 + (Math.random() * 2 - 1) * off, (a.y + b.y) / 2 + (Math.random() - 0.5) * off * 0.6, (a.z + b.z) / 2 + (Math.random() * 2 - 1) * off), b)
    }
    line = next
  }
  return line
}

export function lightning(stage: LabStage, now = (globalThis as { labClock?: LabFrameClock }).labClock?.now ?? (() => performance.now())) {
  const { scene, camera, controls } = stage
  const shares = scene.userData as LabSceneShares
  const flash = (shares.flash ??= { value: 0, from: new Vector3(0, 1, 0) })
  const tint = new Color(COLOR)
  const geometry = new BufferGeometry()
  const list = (size: number) => new BufferAttribute(new Float32Array(MOST * 6 * size), size).setUsage(DynamicDrawUsage)
  const [place, other, look] = [list(3), list(3), list(3)]
  for (const [name, a] of Object.entries({ position: place, other, look })) geometry.setAttribute(name, a)
  const uniforms = { tint: { value: tint }, bright: { value: 0 }, wide: { value: 1 } }
  const bolt = new Mesh(geometry, new ShaderMaterial({ vertexShader: VERTEX, fragmentShader: FRAGMENT, uniforms, transparent: true, depthWrite: false, side: DoubleSide, blending: AdditiveBlending, toneMapped: false }))
  bolt.name = 'bolt'
  bolt.visible = false
  bolt.frustumCulled = false
  bolt.renderOrder = 3
  bolt.userData = { backdrop: true, shadowed: true, low: () => {} }
  // There from the start, dark: a light that came with the first strike would hold the picture up.
  const light = new PointLight(tint, 0, 0, 0)
  light.userData.backdrop = true
  scene.add(bolt, light)

  let used = 0
  function draw(line: Vector3[], thick: (share: number) => number) {
    for (let i = 1; i < line.length && used < MOST; i++, used++) {
      const [a, b] = [line[i - 1]!, line[i]!]
      const [ta, tb] = [thick((i - 1) / line.length), thick(i / line.length)]
      // Two triangles that turn to the camera: which side of the line a corner is on, which way the other end lies, and how thick it is, under 0 for the glow.
      const corners = [[a, b, -1, 1, ta], [a, b, 1, 1, ta], [b, a, 1, -1, tb], [b, a, 1, -1, tb], [a, b, 1, 1, ta], [b, a, -1, -1, tb]] as const
      corners.forEach(([at, to, side, way, wide], k) => {
        const n = used * 6 + k
        place.setXYZ(n, at.x, at.y, at.z)
        other.setXYZ(n, to.x, to.y, to.z)
        look.setXYZ(n, side, way, wide)
      })
    }
  }

  /** The roof or the tree a page has set there is struck, and not the ground within. */
  const topAt = (x: number, z: number) => Math.max(solidsOf(scene).topAt(x, z), shares.topAt?.(x, z) ?? -Infinity)
  const away = () => Math.max(1e-3, camera.position.distanceTo(controls.target))
  /** Before the camera, near what it looks at and beyond, and there where something is high. */
  function somewhere(): Vector3 {
    const ahead = Math.atan2(controls.target.x - camera.position.x, controls.target.z - camera.position.z)
    let best: Vector3 | null = null
    for (let i = 0; i < LOOKS; i++) {
      const [turn, far] = [ahead + (Math.random() * 2 - 1) * SPREAD, away() * (1 + NEAREST + (FARTHEST - NEAREST) * Math.random())]
      const [x, z] = [camera.position.x + Math.sin(turn) * far, camera.position.z + Math.cos(turn) * far]
      const y = topAt(x, z)
      if (!best || y > best.y) best = new Vector3(x, y, z)
    }
    return best!
  }

  let age = Infinity
  let strokes: readonly (readonly [number, number, number])[] = STROKES
  let wait = NaN
  /** Whether it may flash again by the owner's own time: the scene's goes faster at four times the speed, and a page may strike at every step. Kept with the flash, so it holds for all of a scene. */
  const ready = () => now() - (flash.last ?? -Infinity) >= LEAST * 1000
  const still = () => globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false
  function strike(at?: LabPoint): Vector3 {
    const to = at ? vec(at).clone() : somewhere()
    // Only what is given with no height of its own is laid on the ground.
    if (at && !to.y) to.y = topAt(to.x, to.z)
    if (!ready()) return to
    flash.last = now()
    const high = away() * HIGH
    const from = to.clone().add(new Vector3((Math.random() - 0.5) * high * 0.5, high, (Math.random() - 0.5) * high * 0.5))
    used = 0
    const line = jagged(from, to, PARTS)
    draw(line, () => CORE)
    draw(line.filter((_p, i) => i % GLOWS === 0), () => -1)
    for (let i = 0; i < ARMS; i++) {
      const root = Math.floor(line.length * (0.1 + 0.7 * Math.random()))
      const [a, left] = [line[root]!, 1 - root / line.length]
      const end = a.clone().add(new Vector3((Math.random() * 2 - 1) * high * 0.4 * left, -high * (0.12 + 0.3 * Math.random()) * left, (Math.random() * 2 - 1) * high * 0.4 * left))
      draw(jagged(a, end, PARTS - 2), (share) => CORE * 0.6 * (1 - share))
    }
    geometry.setDrawRange(0, used * 6)
    for (const a of [place, other, look]) a.needsUpdate = true
    uniforms.wide.value = away() * WIDE
    light.position.copy(to).lerp(from, 0.45)
    flash.from.copy(light.position)
    strokes = still() ? SOFT : STROKES
    age = 0
    bolt.visible = true
    shine()
    // What it strikes in a wood or on grass catches, unless it rains.
    fieldOf(stage).ignite(to.x, to.z)
    return to
  }
  function shine() {
    const on = age < LASTS
    let bright = 0
    for (const [at, power, fades] of strokes) if (age >= at) bright = Math.max(bright, power * Math.exp(-(age - at) * fades))
    flash.value = on ? bright : 0
    uniforms.bright.value = on ? Math.min(1, bright * 1.6) : 0
    light.intensity = flash.value * BRIGHT
    bolt.visible = on
  }
  const next = (often: number) => Math.max(LEAST, (EVERY.few + (EVERY.many - EVERY.few) * often) * (0.35 - 0.65 * Math.log(1 - Math.random() * 0.98)))

  return {
    strike,
    /** Seconds since the last strike. */
    get age() { return age },
    step(dt: number, often: number) {
      age += dt
      shine()
      if (!(often > 0)) { wait = NaN; return }
      // The first is not long in coming.
      if (Number.isNaN(wait)) wait = Math.max(LEAST, next(often) * 0.3)
      wait -= dt
      if (wait > 0 || age < LEAST || !ready()) return
      wait = next(often)
      strike()
    },
    reset() { age = Infinity; wait = NaN; shine() },
  }
}
