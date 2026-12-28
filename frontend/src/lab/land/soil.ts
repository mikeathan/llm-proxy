import { BufferAttribute, BufferGeometry, Color, Mesh, MeshStandardMaterial, Vector3, Vector4 } from 'three'
import { craterAt } from '../city/ground'
import { noise, noisePicture } from '../noise'
import type { LabLandPlan } from '../../types/labLand'
import { CLIMATES } from './climates'
import { smooth } from './relief'
import { NET as STREETS, type settleOf } from './settle'
import { LEAST_REACH, MOST_REACH, NARROW, outlineOf } from '../outline'

// The ground of the land: one net of points, close together where the scene stands and ever wider apart towards the horizon, and one shader that gives it grass,
// soil, rock, sand and snow by its height and its slope. Its pattern is taken at the size that suits how far off it is seen, so it is as fine at one's feet as
// it is on a far hill.

/** Points along each side: inside the square, and beyond it on each side. A phone does with fewer. */
const NET = { full: { inside: 97, beyond: 26 }, few: { inside: 73, beyond: 20 } }
/** How far the land goes, in sizes. */
export const REACH = 9
/** The town's edge, as the shader takes it. */
function edgeOf(seed: number, mapped: boolean) {
  const { waves, arms } = outlineOf(seed)
  return { edgeLeast: { value: mapped ? 1 : LEAST_REACH }, edgeHigh: { value: new Vector3(...waves.map((w) => w[0])) }, edgeTurn: { value: new Vector3(...waves.map((w) => w[1])) }, armWay: { value: new Vector4(...arms.map((a) => a[0])) }, armLong: { value: new Vector4(...arms.map((a) => a[1])) } }
}
const THROWN = 1.9
/** How much of the woods is seen in the colour of the ground, for where the trees end. */
const WOOD = 0.75

const VERTEX = `
attribute vec4 laid; attribute vec3 state; varying vec3 vLand; varying vec3 vUp; varying vec4 vLaid; varying vec3 vState;`
const HELP = `
uniform sampler2D grain; uniform vec3 cGrass; uniform vec3 cGrass2; uniform vec3 cSoil; uniform vec3 cRock; uniform vec3 cSand; uniform vec3 cSnow; uniform vec3 cWood; uniform vec3 cTown;
uniform float wide; uniform float scale; uniform float bare; uniform float snowline; uniform float shore; uniform float town; uniform float fields; uniform vec3 edgeHigh; uniform vec3 edgeTurn; uniform vec4 armWay; uniform vec4 armLong; uniform float edgeLeast;
varying vec3 vLand; varying vec3 vUp; varying vec4 vLaid; varying vec3 vState;
uniform float metre; uniform float netSeed;
// The same net of streets as in settle.ts.
vec2 onNet(vec2 p) { vec2 a = vec2(p.x * ${Math.cos(STREETS.turn).toFixed(5)} + p.y * ${Math.sin(STREETS.turn).toFixed(5)}, -p.x * ${Math.sin(STREETS.turn).toFixed(5)} + p.y * ${Math.cos(STREETS.turn).toFixed(5)}) / metre; return a + ${STREETS.bend.toFixed(1)} * sin(a.yx / ${STREETS.over.toFixed(1)} + netSeed + vec2(0.0, 1.7)); }
float strip(float x, float every, float half1, float px) { float d = abs(x - floor(x / every + 0.5) * every); return mix(1.0 - smoothstep(half1 - px * 0.5, half1 + px * 0.5 + 0.2, d), 2.0 * half1 / every, smoothstep(0.12, 0.45, px / every)); }
vec4 grainAt(vec2 p, vec2 dx, vec2 dy, float s) { return textureGrad(grain, p * s, dx * s, dy * s); }
float dice(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }
// Fields in rows, each with its own crop and a hedge round it: xyz is the colour, w how much of it is seen.
vec4 fieldAt(vec2 p, float px, float some) {
  p = mat2(0.88, -0.47, 0.47, 0.88) * p + 0.12 * sin(p.yx * 1.7);
  float row = floor(p.y * 1.5);
  p.x += dice(vec2(row, 3.0)) * 7.0;
  vec2 cell = vec2(floor(p.x), row), in1 = abs(vec2(fract(p.x), fract(p.y * 1.5)) - 0.5);
  float crop = dice(cell), edge = max(in1.x, in1.y);
  vec3 c = crop < 0.3 ? vec3(0.36, 0.29, 0.13) : crop < 0.55 ? vec3(0.13, 0.19, 0.055) : crop < 0.75 ? vec3(0.20, 0.25, 0.09) : crop < 0.88 ? vec3(0.17, 0.12, 0.075) : vec3(0.42, 0.36, 0.10);
  c *= 0.86 + 0.28 * dice(cell + 9.0);
  c *= 1.0 + 0.10 * sin((crop < 0.5 ? p.x : p.y) * 190.0) * (1.0 - smoothstep(0.004, 0.014, px));
  c = mix(c, vec3(0.05, 0.075, 0.03), smoothstep(0.478 - px, 0.488, edge) * 0.8);
  return vec4(c, step(dice(cell + 21.0), some));
}`
const PAINT = `
  vec3 up1 = normalize(vUp);
  vec2 onto = vLand.xz - up1.xz * (vLand.y / max(0.35, length(up1.xz) + 0.35));
  vec2 dx1 = dFdx(onto), dy1 = dFdy(onto);
  float off1 = max(0.02 * wide, length(vViewPosition) / scale);
  float lod = log2(off1 * 0.55), step1 = exp2(-floor(lod));
  vec4 fine1 = mix(grainAt(onto, dx1, dy1, step1), grainAt(onto, dx1, dy1, step1 * 0.5), fract(lod));
  vec4 broad = grainAt(onto + 0.21 * wide, dx1, dy1, 0.45 / wide), patch1 = grainAt(onto.yx, dx1.yx, dy1.yx, 2.3 / wide);
  float slope1 = 1.0 - up1.y, rough1 = fine1.g - 0.5;
  float high = vLand.y / wide;
  vec3 ground = mix(cGrass, cGrass2, smoothstep(0.36, 0.64, broad.r * 0.6 + patch1.g * 0.4 + rough1 * 0.25));
  ground = mix(ground, cSoil, smoothstep(0.78 - bare * 0.5, 0.92 - bare * 0.4, patch1.r + rough1 * 0.35));
  float beach1 = 1.0 - smoothstep(0.010, 0.022, high - shore);
  if (fields > 0.0) {
    vec2 p = onto / (0.17 * wide);
    vec4 f = fieldAt(p, length(fwidth(p)), fields);
    ground = mix(ground, f.rgb * (0.8 + 0.4 * fine1.g), f.w * (1.0 - smoothstep(0.02, 0.05, slope1)) * (1.0 - smoothstep(0.1, 0.25, vState.y)) * (1.0 - smoothstep(0.02, 0.2, vState.z)));
  }
  if (vState.z > 0.02) {
    vec2 net = onNet(vLand.xz);
    float px2 = length(fwidth(net)), lived = smoothstep(0.05, 0.4, vState.z + rough1 * 0.2);
    vec3 yard = mix(ground, mix(vec3(0.10, 0.14, 0.055), vec3(0.23, 0.21, 0.16), smoothstep(0.42, 0.6, texture2D(grain, net / 190.0).g)), 0.75);
    float paved = max(strip(net.y, ${STREETS.street.toFixed(1)}, 6.0, px2), strip(net.x, ${STREETS.side.toFixed(1)}, 5.6, px2)), way2 = max(strip(net.y, ${STREETS.street.toFixed(1)}, ${STREETS.half.toFixed(1)}, px2), strip(net.x, ${STREETS.side.toFixed(1)}, ${STREETS.half.toFixed(1)}, px2));
    yard = mix(mix(yard, vec3(0.30, 0.29, 0.27), paved), vec3(0.055, 0.057, 0.06), way2);
    ground = mix(ground, yard * (0.8 + 0.4 * fine1.g), lived * (1.0 - beach1));
  }
  ground = mix(ground, cWood * (0.75 + 0.6 * fine1.g), vState.y * ${WOOD.toFixed(2)});
  float stony = smoothstep(0.17, 0.34, slope1 + rough1 * 0.16 + max(0.0, high - 0.4) * 0.25);
  ground = mix(ground, cRock * (0.72 + 0.6 * fine1.r), stony);
  float white = smoothstep(snowline - 0.05, snowline + 0.07, high + (broad.g - 0.5) * 0.12) * (1.0 - smoothstep(0.24, 0.42, slope1 + rough1 * 0.2));
  ground = mix(ground, cSnow, white);
  float beach = 1.0 - smoothstep(0.010, 0.022, high - shore + rough1 * 0.008);
  ground = mix(ground, cSand, beach * (1.0 - 0.6 * stony));
  ground *= 1.0 - 0.42 * beach * (1.0 - smoothstep(0.0005, 0.005, high - shore));
  // As far as the town goes this way (outline.ts).
  float way = atan(vLand.z, vLand.x + 1e-4);
  float edge = clamp(1.0 + dot(edgeHigh, cos(vec3(2.0, 3.0, 5.0) * way + edgeTurn)), edgeLeast, ${MOST_REACH.toFixed(2)});
  edge = min(${MOST_REACH.toFixed(2)}, edge + dot(armLong, pow(max(cos(way - armWay), 0.0), vec4(${NARROW.toFixed(1)}))));
  float built = 1.0 - smoothstep(town * 0.86, town * 1.12, length(vLand.xz) / edge + (patch1.r - 0.5) * town * 0.9);
  ground = mix(ground, cTown, town > 0.0 ? built : 0.0);
  ground = mix(ground, vLaid.rgb, vLaid.a * smoothstep(0.0, 0.35, vLaid.a + rough1 * 0.5));
  ground *= 0.72 + 0.56 * mix(fine1.g, 0.5, smoothstep(3.0, 9.0, off1 / wide));
  vec3 ash = mix(vec3(0.028, 0.024, 0.021), vec3(0.12, 0.105, 0.09), fine1.r * fine1.g * 1.6);
  ground = mix(ground, ash, 0.95 * smoothstep(0.05, 0.6, vState.x + rough1 * 0.5 * step(0.01, vState.x)));
  diffuseColor.rgb = ground;`
const BEND = `#include <normal_fragment_maps>
  normal = normalize(normal + mat3(viewMatrix) * vec3(fine1.b - 0.5, 0.0, fine1.a - 0.5) * (0.75 + 0.8 * stony) * (1.0 - 0.6 * white));`

/** A line of places from side to side: even inside, then each step longer than the last, out to the horizon. */
function linesOf(size: number, inside: number, beyond: number, reach = REACH): number[] {
  const e = size / 2
  const cell = size / (inside - 1)
  // The step grows by the same share each time, so that the last one ends at the reach.
  let [low, high] = [1.01, 3]
  for (let i = 0; i < 40; i++) {
    const q = (low + high) / 2
    if ((cell * q * (q ** beyond - 1)) / (q - 1) < reach * size) low = q; else high = q
  }
  const out: number[] = []
  let at = e
  for (let k = 1; k <= beyond; k++) out.push((at += cell * low ** k))
  return [...out.map((v) => -v).reverse(), ...Array.from({ length: inside }, (_v, i) => i * cell - e), ...out]
}

export function soilOf(plan: LabLandPlan, few: boolean, wooded: (x: number, z: number) => number, settled: ReturnType<typeof settleOf>) {
  const { size, height, level } = plan
  const { inside, beyond } = few ? NET.few : NET.full
  const lines = linesOf(size, inside, beyond, plan.reach)
  const n = lines.length
  const position = new BufferAttribute(new Float32Array(n * n * 3), 3)
  const laid = new BufferAttribute(new Float32Array(n * n * 4), 4)
  const state = new BufferAttribute(new Float32Array(n * n * 3), 3)
  const own = new Color()
  for (let k = 0; k < n; k++) for (let i = 0; i < n; i++) {
    const [v, x, z] = [k * n + i, lines[i]!, lines[k]!]
    position.setXYZ(v, x, height(x, z), z)
    state.setY(v, wooded(x, z))
    if (settled.any && plan.allows(x, z)) state.setZ(v, settled.builtAt(x, z))
    const paint = Math.abs(x) <= size / 2 && Math.abs(z) <= size / 2 ? plan.paint?.(x, z) : null
    if (paint !== null && paint !== undefined) laid.setXYZW(v, own.set(paint).r, own.g, own.b, 1)
  }
  const first = (position.array as Float32Array).slice()
  const index: number[] = []
  for (let k = 0; k < n - 1; k++) for (let i = 0; i < n - 1; i++) {
    const p = k * n + i
    // The cut goes the other way from square to square, or a slope has stripes.
    if ((i + k) % 2) index.push(p, p + n, p + 1, p + 1, p + n, p + n + 1)
    else index.push(p, p + n, p + n + 1, p, p + n + 1, p + 1)
  }
  const geometry = new BufferGeometry()
  geometry.setAttribute('position', position)
  geometry.setAttribute('laid', laid)
  geometry.setAttribute('state', state)
  geometry.setIndex(index)
  geometry.computeVertexNormals()

  const climate = CLIMATES[plan.climate]
  const colour = (name: 'grass' | 'grass2' | 'soil' | 'rock' | 'sand' | 'snow') => new Color(plan.colors[name] ?? climate[name])
  const wood = climate.leaves.reduce((sum, c) => sum.add(new Color(c)), new Color(0, 0, 0)).multiplyScalar(0.62 / climate.leaves.length)
  const uniforms = {
    grain: { value: noisePicture() }, cGrass: { value: colour('grass') }, cGrass2: { value: colour('grass2') }, cSoil: { value: colour('soil') }, cRock: { value: colour('rock') }, cSand: { value: colour('sand') }, cSnow: { value: colour('snow') },
    ...edgeOf(plan.suburbs?.seed ?? plan.seed, !!plan.suburbs?.mapped),
    cWood: { value: wood }, cTown: { value: new Color('#6f6d68') }, wide: { value: size }, scale: { value: plan.scale }, bare: { value: climate.bare }, snowline: { value: plan.snowline ?? climate.snowline }, shore: { value: level === null ? -1e3 : level / size }, town: { value: plan.town }, fields: { value: plan.fields ?? 0 }, metre: { value: plan.metre }, netSeed: { value: plan.seed },
  }
  const material = new MeshStandardMaterial({ roughness: 0.96, metalness: 0 })
  plan.dress?.(material)
  const before = Object.prototype.hasOwnProperty.call(material, 'onBeforeCompile') ? material.onBeforeCompile.bind(material) : null
  material.onBeforeCompile = (s, gl) => {
    Object.assign(s.uniforms, uniforms)
    s.vertexShader = s.vertexShader.replace('#include <common>', `#include <common>${VERTEX}`).replace('#include <begin_vertex>', '#include <begin_vertex>\nvLand = position; vUp = normal; vLaid = laid; vState = state;')
    // What is laid on the ground comes after its own colour, so the other part is asked first and its text is moved behind this one.
    before?.(s, gl)
    s.fragmentShader = s.fragmentShader.replace('#include <common>', `#include <common>${HELP}`).replace('#include <color_fragment>', `#include <color_fragment>${PAINT}`).replace('#include <normal_fragment_maps>', BEND)
  }
  material.customProgramCacheKey = () => `lab-land${before ? '/dressed' : ''}`
  const mesh = new Mesh(geometry, material)
  mesh.frustumCulled = false
  mesh.receiveShadow = true
  mesh.userData = { shadowed: true, backdrop: true, low: () => {} }

  let dug = 0
  /** The line before a place. */
  const before1 = (v: number) => {
    let [a, b] = [0, n - 2]
    while (a < b) { const m = (a + b + 1) >> 1; if (lines[m]! <= v) a = m; else b = m - 1 }
    return a
  }
  const heightAt = (x: number, z: number) => {
    const [i, k] = [before1(x), before1(z)]
    const share = (v: number, a: number) => Math.max(0, Math.min(1, (v - lines[a]!) / (lines[a + 1]! - lines[a]!)))
    const [u, w, p] = [share(x, i), share(z, k), k * n + i]
    const y = (v: number) => position.getY(v)
    // On the very triangle that is drawn, so that what stands there neither floats nor sinks.
    if ((i + k) % 2) return u + w <= 1 ? y(p) + (y(p + 1) - y(p)) * u + (y(p + n) - y(p)) * w : y(p + n + 1) + (y(p + n) - y(p + n + 1)) * (1 - u) + (y(p + 1) - y(p + n + 1)) * (1 - w)
    return u >= w ? y(p) + (y(p + 1) - y(p)) * u + (y(p + n + 1) - y(p + 1)) * w : y(p) + (y(p + n + 1) - y(p + n)) * u + (y(p + n) - y(p)) * w
  }
  /** Calls with each point within a distance of a place, and how far off it is. */
  const near = (x: number, z: number, radius: number, act: (v: number, far: number) => void) => {
    for (let k = before1(z - radius); k <= before1(z + radius) + 1; k++) for (let i = before1(x - radius); i <= before1(x + radius) + 1; i++) {
      const far = Math.hypot(lines[i]! - x, lines[k]! - z)
      if (far <= radius) act(k * n + i, far)
    }
  }
  function burn(x: number, z: number, radius: number, power = 1) {
    near(x, z, radius, (v, far) => { state.setX(v, Math.max(state.getX(v), Math.min(1, power * (1 - (far / radius) ** 2) * 1.3))) })
    state.needsUpdate = true
  }
  return {
    mesh, heightAt, burn,
    get dug() { return dug },
    slopeAt(x: number, z: number, wideOf = size / 100) {
      const [dx, dz] = [heightAt(x + wideOf, z) - heightAt(x - wideOf, z), heightAt(x, z + wideOf) - heightAt(x, z - wideOf)]
      return 1 - new Vector3(-dx, 2 * wideOf, -dz).normalize().y
    },
    /** Digs a hole with a rim; its sides are a little uneven. */
    dig(x: number, z: number, radius: number, depth: number) {
      dug++
      near(x, z, radius * THROWN, (v, far) => {
        const uneven = 1 + 0.18 * noise((position.getX(v) / radius) * 1.9, dug, (position.getZ(v) / radius) * 1.9, 3)
        position.setY(v, position.getY(v) + craterAt((far / radius) * uneven) * depth)
      })
      position.needsUpdate = true
      geometry.computeVertexNormals()
      burn(x, z, radius * 2.4)
    },
    reset() {
      for (let v = 0; v < state.count; v++) state.setX(v, 0)
      state.needsUpdate = true
      if (!dug) return
      dug = 0
      ;(position.array as Float32Array).set(first)
      position.needsUpdate = true
      geometry.computeVertexNormals()
    },
  }
}

/** How thick the woods are at a place, 0 to 1: they stand together and leave glades. */
export const woodsOf = (size: number, seed: number, much: number) => (x: number, z: number) => {
  const at = 0.5 + 0.5 * noise((x / size) * 1.5 + seed * 3.3, 4.5, (z / size) * 1.5, 4)
  return (much && 1) * smooth(0.62 - 0.35 * much, 0.74 - 0.2 * much, at)
}
