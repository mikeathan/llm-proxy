import { BufferAttribute, BufferGeometry, DataTexture, Group, LinearFilter, Mesh, MeshStandardMaterial, RedFormat, Vector4 } from 'three'
import { noise } from '../looks/noise'
import { HELP } from './look'

// What happens to the ground of a city (ADR-0192): it is burnt and strewn where its houses were hit, and a crater is a real hole in it, with a rim and what was
// thrown out round it. All of it in metres from the middle of the city.

/** Points of the picture of the harm along each side, and how far it reaches, in halves of the city: a blast at its edge burns the fields as well. */
const SIDE = 256
const REACH = 2
const MOST_CRATERS = 8
/** The shape of a crater, in its radii and its depth: how far what was thrown out lies, how high the rim is, and where the flat ground ends. */
const THROWN = 1.9
const RIM = 0.2
const RIM_WIDE = 0.18
const EDGE = 0.95
/** A little under the street, where what was thrown out ends. */
const UNDER = -0.2
const [RINGS, SPOKES] = [44, 112]
const DUG_S = 0.6
/** How long its floor glows, in seconds, and what is left of that. */
const COOLS_S = 14
const EMBERS = 0.12

interface Crater { x: number; z: number; radius: number; depth: number; age: number; mesh: Mesh; heat: { value: number } }

/** A crater is a hole in all that lies flat, water too. */
const HOLES = `
  for (int i = 0; i < ${MOST_CRATERS}; i++) if (holes[i].z > 0.0 && distance(vGround, holes[i].xy) < holes[i].z) discard;`
const PAINT = `
  float hurt = texture2D(harmed, vGround / ${'SPAN'} + 0.5).r * THINS;
  if (hurt > 0.004) {
    float rough1 = n2(vGround * 0.045) * 0.6 + n2(vGround * 0.21) * 0.4, fine = n2(vGround * 0.9);
    float on = clamp(hurt * 1.5 - (1.0 - hurt) * rough1 * 1.1, 0.0, 1.0);
    vec3 ash = mix(vec3(0.030, 0.026, 0.023), vec3(0.135, 0.118, 0.100), rough1 * rough1 + 0.25 * fine);
    ash = mix(ash, vec3(0.185, 0.165, 0.142), smoothstep(0.74, 0.86, n2(vGround * 0.33 + 9.0)) * step(0.45, fine));
    // Away from the worst of it the ground is not burnt but buried: broken stone, brick and dust, in lumps that from far off blur into one.
    float lump = mix(n2(vGround * 0.37) * 0.55 + h1(floor(vGround / 3.0)) * 0.45, 0.5, smoothstep(1.5, 7.0, fwidth(vGround.x) + fwidth(vGround.y)));
    vec3 dust = mix(vec3(0.075, 0.062, 0.050), vec3(0.270, 0.235, 0.190), lump) * (0.65 + 0.7 * n2(vGround * 0.031));
    // Broad drifts and bare swathes, which still show from kilometres off.
    dust *= 0.55 + 0.9 * (n2(vGround * 0.0045 + 17.0) * 0.6 + n2(vGround * 0.014) * 0.4);
    float charred = smoothstep(0.72, 0.98, hurt + (rough1 - 0.5) * 0.45);
    diffuseColor.rgb = mix(diffuseColor.rgb, mix(dust, ash, charred), on * 0.95);
  }`

/** How high a crater stands at a distance from its middle, both in its radii, for a depth of 1. */
export function craterAt(q: number): number {
  if (q >= THROWN) return 0
  if (q < 1) return -(1 - q * q) + RIM * Math.exp(-(((q - 1) / RIM_WIDE) ** 2))
  return RIM * ((THROWN - q) / (THROWN - 1)) ** 2
}

/** `rise`: how high the ground lies before anything is dug into it. */
export function groundOf(half: number, rise: (x: number, z: number) => number = () => 0) {
  const span = half * 2 * REACH
  const data = new Uint8Array(SIDE * SIDE)
  const harmed = new DataTexture(data, SIDE, SIDE, RedFormat)
  harmed.minFilter = harmed.magFilter = LinearFilter
  harmed.needsUpdate = true
  const holes = Array.from({ length: MOST_CRATERS }, () => new Vector4())
  const group = new Group()
  let craters: Crater[] = []

  /** Lets a flat part of the city show what is done to it. Water is holed by a crater like the rest, and neither burns nor is buried. The land round the town thins out what is strewn on it before the picture of the
   * harm ends, or a blast wider than that leaves a square on the fields; the town itself is buried to its last street. */
  function dress(material: MeshStandardMaterial, as: 'town' | 'water' | 'land' = 'town') {
    material.onBeforeCompile = (s) => {
      Object.assign(s.uniforms, { harmed: { value: harmed }, holes: { value: holes } })
      s.vertexShader = s.vertexShader.replace('#include <common>', '#include <common>\nvarying vec2 vGround;').replace('#include <begin_vertex>', '#include <begin_vertex>\nvGround = position.xz;')
      s.fragmentShader = s.fragmentShader.replace('#include <common>', `#include <common>\nuniform sampler2D harmed; uniform vec4 holes[${MOST_CRATERS}]; varying vec2 vGround;${HELP}`)
        .replace('#include <color_fragment>', `#include <color_fragment>${as === 'water' ? '' : PAINT.replace('SPAN', span.toFixed(1)).replace('THINS', as === 'land' ? `clamp((1.0 - length(vGround) / ${(span / 2).toFixed(1)}) * 2.5, 0.0, 1.0)` : '1.0')}${HOLES}`)
    }
    // Or they would be taken for one program.
    if (as !== 'town') material.customProgramCacheKey = () => `lab-ground-${as}`
    return material
  }
  /** Burns the ground round a place, by how hard it is hit there (0 to 1). What is burnt stays so. */
  function burn(x: number, z: number, radius: number, force: (px: number, pz: number) => number) {
    const cell = span / SIDE
    const to = (v: number) => Math.max(0, Math.min(SIDE - 1, Math.floor((v + span / 2) / cell)))
    let any = false
    for (let k = to(z - radius); k <= to(z + radius); k++) for (let i = to(x - radius); i <= to(x + radius); i++) {
      // The last ones stay clean: beyond them the picture goes on as it ends.
      if (!i || !k || i === SIDE - 1 || k === SIDE - 1) continue
      const [px, pz] = [(i + 0.5) * cell - span / 2, (k + 0.5) * cell - span / 2]
      const hard = Math.round(255 * Math.max(0, Math.min(1, force(px, pz))))
      if (hard <= data[k * SIDE + i]!) continue
      data[k * SIDE + i] = hard
      any = true
    }
    if (any) harmed.needsUpdate = true
  }
  const rough = (x: number, z: number, radius: number) => noise((x / radius) * 2.6, 1.7, (z / radius) * 2.6) * 0.7 + noise((x / radius) * 9, 4.1, (z / radius) * 9) * 0.3
  const heightIn = ({ radius, depth }: Pick<Crater, 'radius' | 'depth'>, x: number, z: number) => {
    const q = Math.hypot(x, z) / radius
    if (q >= THROWN) return 0
    // Uneven everywhere but where it meets the flat ground, which must not show through.
    const uneven = Math.min(1, Math.abs(q - EDGE) * 4) * Math.min(1, (THROWN - q) * 4)
    return craterAt(q) * depth + rough(x, z, radius) * depth * 0.09 * uneven
  }

  function shapeOf(c: Pick<Crater, 'x' | 'z' | 'radius' | 'depth'>) {
    const middle = rise(c.x, c.z)
    const [position, color, index]: [number[], number[], number[]] = [[], [], []]
    for (let r = 0; r <= RINGS; r++) for (let s = 0; s <= SPOKES; s++) {
      const turn = ((s % SPOKES) / SPOKES) * Math.PI * 2
      // Rays of what was thrown out: its edge is no circle.
      const far = 1 + (THROWN - 1) * (0.72 + 0.28 * noise(Math.cos(turn) * 3.1, 7.3, Math.sin(turn) * 3.1))
      const q = (r / RINGS) * THROWN
      const out = (q < 1 ? q : 1 + ((q - 1) / (THROWN - 1)) * (far - 1)) * c.radius
      const [x, z] = [Math.cos(turn) * out, Math.sin(turn) * out]
      const end = Math.max(0, (q - 1.25) / (THROWN - 1.25))
      position.push(x, heightIn(c, x, z) * (1 - end) + UNDER * end + rise(c.x + x, c.z + z) - middle, z)
      const spot = 0.5 + 0.5 * rough(x * 1.7, z * 1.7, c.radius)
      const tone = (q < 1 ? 0.035 + 0.075 * q : 0.11 - 0.05 * end) * (0.55 + 0.9 * spot)
      color.push(tone * 1.12, tone * 0.93, tone * 0.76)
      if (r < RINGS && s < SPOKES) {
        const a = r * (SPOKES + 1) + s
        index.push(a, a + 1, a + SPOKES + 1, a + 1, a + SPOKES + 2, a + SPOKES + 1)
      }
    }
    const g = new BufferGeometry()
    g.setAttribute('position', new BufferAttribute(new Float32Array(position), 3))
    g.setAttribute('color', new BufferAttribute(new Float32Array(color), 3))
    g.setIndex(index)
    g.computeVertexNormals()
    return g
  }
  /** Its floor glows in cracks, and cools. */
  function matterOf(heat: { value: number }, radius: number) {
    const material = new MeshStandardMaterial({ vertexColors: true, roughness: 0.96 })
    material.onBeforeCompile = (s) => {
      Object.assign(s.uniforms, { heat, wide: { value: radius } })
      s.vertexShader = s.vertexShader.replace('#include <common>', '#include <common>\nvarying vec2 vGround;').replace('#include <begin_vertex>', '#include <begin_vertex>\nvGround = position.xz;')
      s.fragmentShader = s.fragmentShader.replace('#include <common>', `#include <common>\nuniform float heat; uniform float wide; varying vec2 vGround;${HELP}`)
        .replace('#include <emissivemap_fragment>', `#include <emissivemap_fragment>
  vec2 at = vGround / wide; float q = length(at);
  float crack = 1.0 - smoothstep(0.0, 0.05 + 0.13 * heat, abs(n2(at * 9.0) * 0.6 + n2(at * 23.0) * 0.4 - 0.5));
  diffuseColor.rgb *= 0.7 + 0.6 * n2(at * 60.0);
  totalEmissiveRadiance += vec3(1.0, 0.27, 0.05) * (crack * 1.7 + heat * 0.35) * heat * (1.0 - smoothstep(0.25, 0.85, q));`)
    }
    return material
  }

  const show = (c: Crater, i: number) => {
    const t = Math.min(1, c.age / DUG_S)
    const grown = Math.max(0.01, 1 - (1 - t) ** 3)
    c.mesh.scale.setScalar(grown)
    c.heat.value = EMBERS + (1 - EMBERS) * Math.exp(-c.age / COOLS_S)
    holes[i]!.set(c.x, c.z, c.radius * EDGE * grown, 0)
  }
  /** Digs a crater; false when there are as many as can be drawn. */
  function dig(x: number, z: number, radius: number, depth: number): boolean {
    if (craters.length >= MOST_CRATERS) return false
    const heat = { value: 1 }
    const mesh = new Mesh(shapeOf({ x, z, radius, depth }), matterOf(heat, radius))
    mesh.position.set(x, rise(x, z), z)
    mesh.receiveShadow = true
    mesh.userData = { shadowed: true, backdrop: true, low: () => {} }
    group.add(mesh)
    const crater = { x, z, radius, depth, age: 0, mesh, heat }
    craters.push(crater)
    show(crater, craters.length - 1)
    burn(x, z, radius * 3.2, (px, pz) => 1.25 - Math.hypot(px - x, pz - z) / (radius * 2.6))
    return true
  }
  return {
    group, dress, burn, dig,
    get dug() { return craters.length },
    /** How much of the ground at a place is burnt, 0 to 1. */
    burntAt(x: number, z: number) {
      const [i, k] = [x, z].map((v) => Math.floor(((v + span / 2) / span) * SIDE)) as [number, number]
      return i < 0 || k < 0 || i >= SIDE || k >= SIDE ? 0 : data[k * SIDE + i]! / 255
    },
    /** How much higher the ground is than before anything was dug: 0 but in and round a crater, where the deepest counts. */
    heightAt(x: number, z: number) {
      let [low, high] = [0, 0]
      for (const c of craters) { const y = heightIn(c, x - c.x, z - c.z); low = Math.min(low, y); high = Math.max(high, y) }
      return low < 0 ? low : high
    },
    step(dt: number) { craters.forEach((c, i) => { c.age += dt; show(c, i) }) },
    reset() {
      for (const { mesh } of craters) { mesh.removeFromParent(); mesh.geometry.dispose(); (mesh.material as MeshStandardMaterial).dispose() }
      craters = []
      for (const hole of holes) hole.set(0, 0, 0, 0)
      data.fill(0)
      harmed.needsUpdate = true
    },
  }
}
