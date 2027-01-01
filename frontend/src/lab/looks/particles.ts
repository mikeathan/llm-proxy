import { AdditiveBlending, BufferAttribute, BufferGeometry, Color, CustomBlending, DynamicDrawUsage, NormalBlending, OneFactor, OneMinusSrcAlphaFactor, Points, ShaderMaterial, Vector2, Vector3 } from 'three'
import { noisePicture } from './noise'
import { selfShade } from './selfShade'
import type { LabParticleKind, LabParticleOptions, LabPuff, LabSceneShares, LabStage } from '../../types/lab'

// Smoke, fire, spray and sparks for the Lab's stage: soft, lit puffs with noise in them. They are moved here, on the processor, up to a fixed number, and drawn
// in one call.

interface Kind { gravity: number; blown: number; drag: number; turbulence: number; shines: boolean; soft: number; /** How far a puff is broken into single drops, 0 to 1. */ speckle?: number; puff: Required<Pick<LabPuff, 'life' | 'size' | 'grow' | 'color' | 'opacity' | 'heat'>> }
const KINDS: Record<LabParticleKind, Kind> = {
  smoke: { gravity: -0.4, blown: 0.9, drag: 0.6, turbulence: 0.8, shines: false, soft: 1, puff: { life: 5, size: 1, grow: 3, color: '#8a8580', opacity: 0.85, heat: 0 } },
  fire: { gravity: -2, blown: 0.35, drag: 0.8, turbulence: 1.5, shines: true, soft: 1, puff: { life: 1.2, size: 0.7, grow: -0.5, color: '#ff7a1e', opacity: 0.6, heat: 1.5 } },
  spray: { gravity: 9.8, blown: 0.5, drag: 0.3, turbulence: 0.3, shines: false, soft: 0.6, speckle: 0.75, puff: { life: 1.8, size: 0.25, grow: 3, color: '#eef6fa', opacity: 0.6, heat: 0 } },
  sparks: { gravity: 9.8, blown: 0.3, drag: 0.1, turbulence: 0, shines: true, soft: 0, puff: { life: 1.5, size: 0.08, grow: 0, color: '#ffb050', opacity: 1, heat: 2 } },
}
const DEFAULT_MAX = 2000
const MOST = 8000
/** No puff is drawn wider than so many pixels, or than this computer can: some phones stop at 511. */
const MOST_WIDE = 900
const PLAIN = [1, 1, 1] as const
const FADE_IN = 0.08
/** How fast a puff takes on the speed of the air it is in, a second. */
const CARRIED = 4
/** So many puffs a picture are looked at for whether they are inside something solid (fx.world), each at its turn. */
const LOOKED_AT = 160
/** So many puffs a picture are asked anew what ground they are over; each is asked when it is made. */
const GROUNDED = 40
/** What a puff over no known ground has under it. */
const NO_GROUND = 1e6
/** How much lighter or darker one puff is than another, so that a cloud of them has folds. */
const VARIED = 0.3
/** How much of the light of the sky falls on a cloud, how often it is worked out how far the sun gets into it, in seconds, and how dark what floats may be: grains
 * so fine throw light to each other, and even the soot of burning oil is not black (as a share of all light). */
const [SKYLIT, SHADED_S, FLOATS] = [0.9, 0.1, 0.035]

/** How much of what is behind it a flame hides: with nothing hidden, a front seen along its length added up to a sheet of white. */
const HIDES = '0.85'

const VERTEX = `
attribute vec4 tint; attribute vec4 state; attribute vec2 rise; uniform float tall; uniform float most; uniform float soft; uniform float melts;
varying vec4 vTint; varying vec3 vState; varying vec3 vRise; varying float vSun;
void main() {
  vTint = tint; vSun = rise.y; vState = state.yzw;
  vec4 at = modelViewMatrix * vec4(position, 1.0);
  gl_Position = projectionMatrix * at;
  float asked = tall * state.x * projectionMatrix[1][1] / max(0.05, -at.z);
  gl_PointSize = min(asked, most);
  // One right before the eye would lie over all of the picture: it thins away, and at last is not drawn, which is also the dearest there is.
  float near = mix(1.0, smoothstep(0.3, 1.3, -at.z / max(1e-6, state.x)), step(0.01, soft));
  vTint.a *= near;
  if (near <= 0.0) gl_PointSize = 0.0;
  // How high over the ground it is, in its own radius, how much a step up the puff is a step up the world, and whether that counts: seen from above it lies flat.
  // What is drawn of it: a computer draws no point larger than so many pixels.
  float over = rise.x / max(1e-6, state.x * 0.5 * min(1.0, most / max(asked, 1e-6)));
  float upright = abs(viewMatrix[1][1]);
  vRise = vec3(over, upright, melts * smoothstep(0.0, 0.35, upright) * step(-1.0, over));
}`
const FRAGMENT = `
uniform sampler2D grain; uniform vec3 light; uniform float soft; uniform float dim; uniform float speckle; uniform vec3 sky; uniform float flame;
varying vec4 vTint; varying vec3 vState; varying vec3 vRise; varying float vSun;
void main() {
  vec2 p = gl_PointCoord * 2.0 - 1.0; p.y = -p.y;
  float r = dot(p, p);
  if (r > 1.0) discard;
  // A tongue of flame is narrow, and more so towards its top.
  float inside = 1.0 - r;
  if (flame > 0.0) { float w = p.x * (1.45 + 0.75 * p.y); inside = max(0.0, 1.0 - w * w - p.y * p.y); }
  float turn = vState.x * 6.283;
  vec2 q = mat2(cos(turn), -sin(turn), sin(turn), cos(turn)) * p * 0.3 + vState.x * 7.0;
  // What burns streams up through it.
  if (flame > 0.0) q = p * vec2(0.34, 0.2) + vec2(vState.x * 7.0, vState.x * 3.0 - vState.y * 0.55);
  vec4 n = texture2D(grain, q + vState.y * 0.05);
  float body = mix(1.0 - r, smoothstep(0.08, 0.38, (1.0 - r) * (n.r * 2.6 - 0.75)), soft);
  // It has no edge: thin outside it is a deep red, and yellow only where much of it burns.
  if (flame > 0.0) body = inside * smoothstep(0.2, 0.75, n.r * 0.75 + inside * 0.45);
  // Water is drops and not a solid ball: what a finer grain leaves between them is let through, the more towards the edge.
  float fine = texture2D(grain, q * 4.3 - vState.y * 0.11).g;
  body *= mix(1.0, min(1.0, 1.6 * smoothstep(0.35 + 0.3 * r, 0.75, fine)), speckle);
  // Where it goes into the ground it thins away, or the ground would cut it off along a straight line.
  body *= mix(1.0, smoothstep(0.0, 0.4, vRise.x + p.y * vRise.y), vRise.z);
  vec3 normal = normalize(vec3(p + (n.ba - 0.5) * 2.6 * soft, sqrt(1.0 - r) + 0.25));
  // The sun reaches what the cloud before it lets through, and is scattered on inside it; the sky lights it from all sides.
  float direct = (0.16 + 0.3 * vSun + 0.95 * vSun * max(0.0, dot(normal, light))) * dim;
  vec3 lit = mix(vec3(dim), (direct + sky) * (0.72 + 0.56 * n.g), soft);
  float hot = vState.z * (0.4 + n.g);
  vec3 colour = vTint.rgb * mix(lit, vec3(1.0), min(1.0, hot)) + mix(vec3(1.0, 0.36, 0.08), vec3(1.0, 0.2 + 0.42 * body, 0.02 + 0.2 * body * body), flame) * hot * mix(1.0, 0.35 + body, flame);
  gl_FragColor = vec4(colour, vTint.a * body);
  if (gl_FragColor.a < 0.004) discard;
  #include <tonemapping_fragment>
  #include <colorspace_fragment>
  if (flame > 0.0) gl_FragColor = vec4(gl_FragColor.rgb * gl_FragColor.a, gl_FragColor.a * ${HIDES});
}`

/** How wide a puff is drawn a part of the way through its life. `grow` counts in the puff's own size, not in units a second: asked for a campfire, a model gave a
 * puff of 0.3 a growth of 1.8 and seven seconds, and in units a second its smoke hid the island. */
export const widthOf = (radius: number, grow: number, part: number) => Math.max(0.001, 2 * radius * (1 + grow * part))

/** The colour of a stuff as it hangs in the air: no darker than so much of all light, in its own hue. */
export function paler(colour: Color, least: number): Color {
  const bright = 0.2126 * colour.r + 0.7152 * colour.g + 0.0722 * colour.b
  if (bright >= least) return colour
  const by = least - bright
  return colour.setRGB(colour.r + by, colour.g + by, colour.b + by)
}

const point = (v: LabPuff['position'] | undefined, into: Vector3) => (Array.isArray(v) ? into.fromArray(v) : v ? into.copy(v) : into.set(0, 0, 0))

/** A cloud of puffs in the scene. `emit` adds some; when there is no room the oldest go. */
export function particles(stage: LabStage, options: LabParticleOptions = {}) {
  const kind = KINDS[options.kind ?? 'smoke'] ?? KINDS.smoke
  const max = Math.min(MOST, options.max ?? DEFAULT_MAX)
  const { gravity, drag = kind.drag, turbulence = kind.turbulence, flow, tone, lit = 0 } = options
  const [at, speed, colour] = [new Float32Array(max * 3), new Float32Array(max * 3), new Float32Array(max * 3)]
  const [age, life, wide, grow, dense, seed, heat] = Array.from({ length: 7 }, () => new Float32Array(max)) as [Float32Array, Float32Array, Float32Array, Float32Array, Float32Array, Float32Array, Float32Array]
  const speckle = options.speckle ?? kind.speckle ?? 0
  /** Smoke and fire thin away where they go into the ground. Spray is single drops that start on the water, and would be gone. */
  const melts = kind.soft > 0 && !speckle
  const flames = kind.shines && kind.soft > 0
  const depth = new Float32Array(max)
  /** The share of the sun that reaches each through the others. */
  const sunlit = new Float32Array(max).fill(1)
  const shade = !kind.shines && kind.soft > 0 ? selfShade(max) : null
  const widthNow = (i: number) => widthOf(wide[i]!, grow[i]!, Number.isFinite(life[i]!) ? age[i]! / life[i]! : 0)
  const denseNow = (i: number) => dense[i]! * (Number.isFinite(life[i]!) ? 1 - (age[i]! / life[i]!) ** 2 : 1)
  let shaded = Infinity
  /** The top of the ground or the water under each; not a number where none is known. */
  const under = new Float32Array(max).fill(NaN)
  let order: number[] = []
  let next = 0
  /** Nothing has moved since the page was built, or since all was taken away. */
  let still = true

  const geometry = new BufferGeometry()
  const buffer = (name: string, n: number) => {
    const a = new BufferAttribute(new Float32Array(max * n), n)
    a.setUsage(DynamicDrawUsage)
    geometry.setAttribute(name, a)
    return a
  }
  const [position, tint, state, rise] = [buffer('position', 3), buffer('tint', 4), buffer('state', 4), buffer('rise', 2)]
  geometry.setDrawRange(0, 0)
  const material = new ShaderMaterial({
    vertexShader: VERTEX, fragmentShader: FRAGMENT, transparent: true, depthWrite: false, blending: flames ? CustomBlending : kind.shines ? AdditiveBlending : NormalBlending, ...(flames ? { blendSrc: OneFactor, blendDst: OneMinusSrcAlphaFactor } : {}),
    uniforms: { grain: { value: noisePicture() }, tall: { value: 1 }, most: { value: MOST_WIDE }, light: { value: new Vector3(0.4, 0.8, 0.4) }, soft: { value: kind.soft }, melts: { value: melts ? 1 : 0 }, dim: { value: 1 }, speckle: { value: speckle }, sky: { value: new Color(0, 0, 0) }, flame: { value: flames ? 1 : 0 } },
  })
  const points = new Points(geometry, material)
  points.frustumCulled = false
  points.userData.backdrop = true
  points.renderOrder = 2
  const buffered = new Vector2()
  let asks = true
  points.onBeforeRender = (gl) => {
    if (asks) {
      asks = false
      const context = gl.getContext()
      material.uniforms.most!.value = Math.min(MOST_WIDE, context.getParameter(context.ALIASED_POINT_SIZE_RANGE)?.[1] ?? MOST_WIDE)
    }
    material.uniforms.tall!.value = gl.getRenderTarget()?.height ?? gl.getDrawingBufferSize(buffered).y
    const { air } = stage.scene.userData as LabSceneShares
    if (air) (material.uniforms.sky!.value as Color).lerpColors(air.top, air.horizon, 0.5).multiplyScalar(SKYLIT)
    if (stage.sun) {
      material.uniforms.light!.value.copy(stage.sun.position).sub(stage.sun.target.position).transformDirection(stage.camera.matrixWorldInverse)
      // What does not shine of itself has only the light there is: by night it is dim, and in the colour of a low sun it is not white.
      const { intensity, color } = stage.sun
      material.uniforms.dim!.value = Math.max(lit, kind.shines ? Math.min(1.1, 0.35 + intensity * 0.3) : Math.min(1.1, 0.1 + intensity * 0.36 * (0.3 * color.r + 0.6 * color.g + 0.1 * color.b)))
    }
  }
  stage.scene.add(points)

  const shares = stage.scene.userData as LabSceneShares
  const [from, going, tinge] = [new Vector3(), new Vector3(), new Color()]
  function emit(puff: LabPuff) {
    const p = { ...kind.puff, count: 1, spread: 0, scatter: 0, ...puff }
    point(puff.position, from)
    point(puff.velocity, going)
    tinge.set(p.color)
    paler(tinge, FLOATS)
    const vary = kind.shines ? 0 : VARIED
    const top = still || !melts ? NaN : (shares.topAt?.(from.x, from.z) ?? NaN)
    const off = (by: number) => (Math.random() + Math.random() + Math.random() - 1.5) * by
    for (let n = 0; n < Math.min(p.count, max); n++) {
      const i = next
      next = (next + 1) % max
      at.set([from.x + off(p.spread), from.y + off(p.spread), from.z + off(p.spread)], i * 3)
      speed.set([going.x + off(p.scatter), going.y + off(p.scatter), going.z + off(p.scatter)], i * 3)
      const tone = 1 + (Math.random() * 2 - 1) * vary
      colour.set([tinge.r * tone, tinge.g * tone, tinge.b * tone], i * 3)
      life[i] = p.life * (0.7 + Math.random() * 0.6)
      // What is there before time passes belongs to the first picture, and is seen in it: it does not begin to appear only then.
      age[i] = still && Number.isFinite(life[i]!) ? life[i]! * FADE_IN : 0
      wide[i] = p.size * (0.7 + Math.random() * 0.6)
      grow[i] = p.grow
      dense[i] = p.opacity
      seed[i] = Math.random()
      heat[i] = p.heat
      under[i] = top
      sunlit[i] = NaN
    }
  }
  const [out, goes] = [new Vector3(), new Vector3()]
  let turn = 0
  let asked = 0
  /** They drift over hills and out over water: some at a time are asked again what is under them. */
  function ground() {
    const { topAt } = shares
    if (!topAt || !melts) return
    for (let n = Math.min(GROUNDED, order.length); n > 0; n--) {
      const i = order[asked++ % order.length]!
      under[i] = topAt(at[i * 3]!, at[i * 3 + 2]!) ?? NaN
    }
  }
  /** What is solid lets no puff through: one that got in comes out at the nearest side, and goes along with it. */
  function around() {
    const { world } = shares
    if (!world || !order.length) return
    for (let n = 0; n < Math.min(LOOKED_AT, order.length); n++) {
      const k = order[turn++ % order.length]! * 3
      if (!world.outOf(at[k]!, at[k + 1]!, at[k + 2]!, out, goes)) continue
      for (const [a, axis] of (['x', 'y', 'z'] as const).entries()) {
        const back = out[axis] - at[k + a]!
        at[k + a] = out[axis]
        if (back * speed[k + a]! < 0) speed[k + a]! *= -0.2
        speed[k + a]! += goes[axis] * 0.5
      }
    }
  }
  function move(dt: number, time: number) {
    const { wind, metre = 1 } = shares
    const blows = !flow && wind?.lengthSq() ? 1 - Math.exp(-kind.blown * dt) : 0
    const slow = flow ? 1 : Math.exp(-drag * dt)
    // What falls does so as fast as all else in the scene; what rises has a pace of its own.
    const pull = typeof gravity === 'function' ? gravity() : (gravity ?? (kind.gravity > 0 ? (shares.gravity ?? kind.gravity) : kind.gravity))
    const fall = flow ? 0 : pull * dt
    const taken = 1 - Math.exp(-CARRIED * dt)
    const eye = stage.camera.position
    const ahead = stage.camera.getWorldDirection(going)
    order = []
    still = false
    for (let i = 0; i < max; i++) {
      if (!(life[i]! > 0)) continue
      age[i]! += dt
      if (age[i]! >= life[i]!) { life[i] = 0; continue }
      const k = i * 3
      const [x, y, z] = [at[k]!, at[k + 1]!, at[k + 2]!]
      if (flow) {
        const air = flow(x, y, z, time)
        for (let a = 0; a < 3; a++) speed[k + a]! += (air[a]! - speed[k + a]!) * taken
      }
      if (blows) {
        speed[k]! += (wind!.x * metre - speed[k]!) * blows
        speed[k + 1]! += wind!.y * metre * blows
        speed[k + 2]! += (wind!.z * metre - speed[k + 2]!) * blows
      }
      const push = turbulence * dt
      const s = seed[i]! * 40
      speed[k] = speed[k]! * slow + Math.sin(y * 1.3 + time + s) * push
      speed[k + 1] = (speed[k + 1]! - fall) * slow + Math.sin(x * 1.1 + z + s) * push * 0.5
      speed[k + 2] = speed[k + 2]! * slow + Math.cos(y * 1.2 - time + s) * push
      at[k] = x + speed[k]! * dt
      at[k + 1] = y + speed[k + 1]! * dt
      at[k + 2] = z + speed[k + 2]! * dt
      depth[i] = (at[k]! - eye.x) * ahead.x + (at[k + 1]! - eye.y) * ahead.y + (at[k + 2]! - eye.z) * ahead.z
      order.push(i)
    }
    around()
    ground()
    // See-through puffs and flames are drawn from the far one to the near one; sparks add up in any order.
    if (!kind.shines || flames) order.sort((a, b) => depth[b]! - depth[a]!)
    shaded += dt
    if (shade && stage.sun && shaded >= SHADED_S) {
      shaded = 0
      shade(order, at, widthNow, denseNow, goes.copy(stage.sun.position).sub(stage.sun.target.position), sunlit)
    }
    order.forEach((i, n) => {
      const part = Number.isFinite(life[i]!) ? age[i]! / life[i]! : FADE_IN
      const fade = Math.min(1, part / FADE_IN) * (Number.isFinite(life[i]!) ? (1 - part * part) : 1)
      position.setXYZ(n, at[i * 3]!, at[i * 3 + 1]!, at[i * 3 + 2]!)
      const [r, g, b] = tone ? tone(at[i * 3]!, at[i * 3 + 1]!, at[i * 3 + 2]!) : PLAIN
      tint.setXYZW(n, colour[i * 3]! * r, colour[i * 3 + 1]! * g, colour[i * 3 + 2]! * b, dense[i]! * fade)
      state.setXYZW(n, widthOf(wide[i]!, grow[i]!, Number.isFinite(life[i]!) ? part : 0), seed[i]!, age[i]!, heat[i]! * (1 - part) ** 2)
      rise.setXY(n, Number.isFinite(under[i]!) ? at[i * 3 + 1]! - under[i]! : NO_GROUND, sunlit[i]! >= 0 ? sunlit[i]! : 1)
    })
    geometry.setDrawRange(0, order.length)
    for (const a of [position, tint, state, rise]) {
      a.clearUpdateRanges()
      a.addUpdateRange(0, order.length * a.itemSize)
      a.needsUpdate = true
    }
  }
  stage.onFrame(move)
  return { emit, mesh: points, clear: () => { still = true; shaded = Infinity; life.fill(0); order = []; geometry.setDrawRange(0, 0) }, get alive() { return order.length } }
}
