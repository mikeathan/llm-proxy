import { type BufferGeometry, type Color, DynamicDrawUsage, Group, InstancedBufferAttribute, InstancedMesh, Matrix4, MeshStandardMaterial, type Object3D, type PerspectiveCamera, Vector3 } from 'three'
import type { LabPlantShapes, LabRoot, LabStand } from '../../types/lab/land'
import { noisePicture } from '../looks/noise'
import { rootsOf } from './stand/roots'
import { FALLEN, FELLED, GONE, STUMP, WHOLE } from './stand/states'

// Many copies of a few shapes that stand about: trees, stones, houses. Each shape is one for near and one for far, and which a copy is drawn with follows the
// camera; those behind it are not drawn at all.

/** The most a quake bends what grows, as the wind does. */
const QUAKED = 0.3
/** So little of the way to what is looked at has the camera to move before they are sorted anew. */
const MOVED = 0.04
/** As the cosine of the angle from where the camera looks: beyond this nothing is seen, with room for a turn of it before the next sorting. */
const BESIDE = 0.35
/** A felled tree lies down in so many seconds, not quite flat. */
const LIES_IN = 1.3
const LIES = 1.42
/** Two places nearer than this are the same root. */
const ROOT = 0.01

/** Wood is no colour of its copy, but it burns with it. */
const COLOUR = `
#include <color_vertex>
{ float alive = mix(0.12, 1.0, smoothstep(0.012, 0.04, max(instanceColor.r, max(instanceColor.g, instanceColor.b))));
  vBurnt = step(alive, 0.5);
  vColor.rgb = color * mix(vec3(alive), instanceColor.rgb, own); }`
/** A plant bends with the wind, whichever way it is turned. One the camera would be inside draws in its height; every other stays, also before what is looked
 * at. */
const VERTEX = `
#include <begin_vertex>
{ vLeaf = position; vLeafy = leaf; vCard = card;
  vec3 root = instanceMatrix[3].xyz;
  float high1 = length(instanceMatrix[1].xyz);
  if (leaf > -1.5) {
    float level1 = clamp(eye.y - root.y, 0.3 * high1, high1);
    float inside = 1.0 - smoothstep(0.35, 0.45, distance(eye, root + vec3(0.0, level1, 0.0)) / high1);
    if (leaf > -0.5) {
      float bends = position.y * position.y * (0.35 + 0.65 * leaf);
      vec2 blown = sway * (0.6 + 0.4 * sin(time * 1.3 + root.x * 0.31 + root.z * 0.23)) + 0.006 * leaf * vec2(sin(time * 2.3 + root.x + position.x * 9.0), cos(time * 1.9 + root.z + position.z * 9.0));
      transformed.x += dot(blown, normalize(instanceMatrix[0].xz)) * bends;
      transformed.z += dot(blown, normalize(instanceMatrix[2].xz)) * bends;
    }
    transformed *= 1.0 - inside;
  } }`
const FRAGMENT = `#include <color_fragment>
  if (vLeafy > 0.05) {
    vec4 l = texture2D(grain, vLeaf.xy * 1.9 + vLeaf.zx * 1.1);
    vec4 k = texture2D(grain, vLeaf.zy * 3.7 + 0.3);
    // A cluster of leaves ends raggedly, with gaps in it: its own shape is never seen.
    if (vCard.x > -0.5) {
      float kind = floor(vCard.x * 0.5);
      vec2 c = vec2(vCard.x - 2.0 * kind, vCard.y) * 2.0 - 1.0;
      float tear = texture2D(grain, c * 0.6 + kind * vec2(0.37, 0.61)).g;
      // Seen along its own plane a cluster is a smear of streaks: the more it is turned away, the less of it is drawn.
      float faces = abs(dot(normalize(cross(dFdx(vViewPosition), dFdy(vViewPosition))), normalize(vViewPosition)));
      if (length(c) + (tear - 0.5) * 2.6 > 0.82 - 1.6 * (1.0 - smoothstep(0.12, 0.5, faces))) discard;
      l = texture2D(grain, c * 0.55 + kind * vec2(0.21, 0.43));
      k = texture2D(grain, c * 1.3 + kind * vec2(0.11, 0.83));
    }
    // Fire leaves a crown thin: most of its leaves are gone, and the sky is seen through.
    if (vBurnt > 0.5 && l.g + k.g < 1.08) discard;
    diffuseColor.rgb *= 0.55 + 0.95 * mix(l.g, k.g, 0.5);
  }`

function matter(uniforms: object, double: boolean) {
  const material = new MeshStandardMaterial({ vertexColors: true, roughness: 0.9, side: double ? 2 : 0 })
  material.onBeforeCompile = (s) => {
    Object.assign(s.uniforms, uniforms)
    s.vertexShader = s.vertexShader.replace('#include <common>', '#include <common>\nattribute float leaf; attribute float own; attribute vec2 card; uniform vec3 eye; uniform vec2 sway; uniform float time; varying vec3 vLeaf; varying float vLeafy; varying vec2 vCard; varying float vBurnt;').replace('#include <color_vertex>', COLOUR).replace('#include <begin_vertex>', VERTEX)
    s.fragmentShader = s.fragmentShader.replace('#include <common>', '#include <common>\nuniform sampler2D grain; varying vec3 vLeaf; varying float vLeafy; varying vec2 vCard; varying float vBurnt;').replace('#include <color_fragment>', FRAGMENT)
  }
  material.customProgramCacheKey = () => 'lab-stands'
  return material
}


/** `size` is about how wide the scene is. */
export function standsOf<K extends string>(size: number) {
  const group = new Group()
  const uniforms = { time: { value: 0 }, sway: { value: { x: 0, y: 0 } }, eye: { value: new Vector3() }, grain: { value: noisePicture() } }
  const all: LabStand<K>[] = []
  const add = (kind: K, shapes: LabPlantShapes, room: number, most: number, { shadow = true, double = false } = {}): LabStand<K> | null => {
    if (room < 1) return null
    const material = matter(uniforms, double)
    const make = (shape: BufferGeometry, count: number, casts: boolean) => {
      const mesh = new InstancedMesh(shape, material, count)
      mesh.instanceColor = new InstancedBufferAttribute(new Float32Array(count * 3).fill(1), 3)
      for (const a of [mesh.instanceMatrix, mesh.instanceColor]) a.setUsage(DynamicDrawUsage)
      mesh.count = 0
      mesh.frustumCulled = false
      mesh.castShadow = casts
      mesh.receiveShadow = true
      mesh.userData = { shadowed: true, backdrop: true, grows: true, low: () => {} }
      // A ray for what is pointed at need not try some thousand leaves.
      mesh.raycast = () => {}
      group.add(mesh)
      return mesh
    }
    shapes.near.computeBoundingBox()
    const near = Math.min(room, Math.ceil(most))
    const stand: LabStand<K> = { kind, count: 0, room, most: near, high: shapes.near.boundingBox!.max.y, matrices: new Float32Array(room * 16), colors: new Float32Array(room * 3), state: new Uint8Array(room), near: make(shapes.near, near, shadow), far: make(shapes.far, room, false) }
    all.push(stand)
    return stand
  }
  const put = (stand: LabStand<K>, matrix: Matrix4, color: Color) => {
    const i = stand.count++
    matrix.toArray(stand.matrices, i * 16)
    color.toArray(stand.colors, i * 3)
  }

  /** Those that were knocked over: which way, and since when. */
  const felled = new Map<LabStand<K>, Map<number, { axis: Vector3; since: number }>>()
  let settles = -Infinity
  const [turn, lies] = [new Matrix4(), new Matrix4()]
  const sorted = { eye: new Vector3(Infinity, 0, 0), aim: new Vector3(), quality: 1 }
  const [eye, aim, off, way] = [uniforms.eye.value, new Vector3(), new Vector3(), new Vector3()]
  const anew = () => { sorted.eye.set(Infinity, 0, 0) }
  const RINGS = 96
  const rings = new Uint16Array(RINGS)
  /** As far as the near shapes reach: counted in rings, which is quicker than putting some thousand in order. */
  function reachOf({ matrices, high }: LabStand<K>, count: number, room: number): number {
    rings.fill(0)
    const step = (size * 3) / RINGS
    // Those behind the camera take none of the near shapes, or half of them were spent where nobody looks.
    for (let i = 0; i < count; i++) {
      off.fromArray(matrices, i * 16 + 12).sub(eye)
      const away = off.length()
      const ring = Math.floor(away / step)
      if (ring < RINGS && off.dot(way) >= BESIDE * away - size * 0.1) rings[ring]!++
    }
    // What is a few dots high needs no more than its far shape.
    const small = 45 * high * (matrices[5] || 1)
    let sum = 0
    for (let r = 0; r < RINGS; r++) { sum += rings[r]!; if (sum > room) return Math.min(small, (r + 0.5) * step) }
    return Math.min(small, RINGS * step)
  }
  function draw(stand: LabStand<K>, quality: number) {
    const { matrices, near, far, colors, state } = stand
    const [count, room] = [Math.floor(stand.count * quality), Math.floor(stand.most * quality)]
    const limit = reachOf(stand, count, room)
    let [n, f] = [0, 0]
    for (let i = 0; i < count; i++) {
      if (state[i] === GONE) continue
      off.fromArray(matrices, i * 16 + 12).sub(eye)
      const away = off.length()
      const isNear = n < room && away < limit
      // What stands behind the camera may still throw its shadow into the picture when it is near.
      if (!isNear && off.dot(way) < BESIDE * away - size * 0.1) continue
      const mesh = isNear ? near : far
      const k = isNear ? n++ : f++
      for (let e = 0; e < 16; e++) mesh.instanceMatrix.array[k * 16 + e] = matrices[i * 16 + e]!
      const fell = state[i] === FELLED ? felled.get(stand)?.get(i) : undefined
      if (fell) {
        const t = Math.max(0, Math.min(1, (uniforms.time.value - fell.since) / LIES_IN))
        lies.fromArray(matrices, i * 16).setPosition(0, 0, 0).premultiply(turn.makeRotationAxis(fell.axis, LIES * t * t))
        for (let e = 0; e < 12; e++) mesh.instanceMatrix.array[k * 16 + e] = lies.elements[e]!
      }
      if (state[i] === FALLEN) mesh.instanceMatrix.array[k * 16 + 5]! *= STUMP
      const dark = state[i] && state[i] !== FELLED ? 0.09 : 1
      for (let e = 0; e < 3; e++) mesh.instanceColor!.array[k * 3 + e] = colors[i * 3 + e]! * dark
    }
    for (const [mesh, drawn] of [[near, n], [far, f]] as const) {
      mesh.count = drawn
      mesh.visible = drawn > 0
      for (const a of [mesh.instanceMatrix, mesh.instanceColor!]) { a.clearUpdateRanges(); a.addUpdateRange(0, drawn * a.itemSize); a.needsUpdate = true }
    }
  }
  /** Gives each the shape for how far off it is. `parent` is what they stand in, whose units theirs are. */
  function sort(camera: PerspectiveCamera, target: Vector3, parent: Object3D, quality: number) {
    parent.worldToLocal(eye.setFromMatrixPosition(camera.matrixWorld))
    parent.worldToLocal(aim.copy(target))
    const long = Math.max(1e-6, eye.distanceTo(aim))
    if (quality === sorted.quality && eye.distanceTo(sorted.eye) < MOVED * long && aim.distanceTo(sorted.aim) < MOVED * long) return
    sorted.eye.copy(eye)
    sorted.aim.copy(aim)
    sorted.quality = quality
    way.copy(aim).sub(eye).divideScalar(long)
    for (const stand of all) draw(stand, quality)
  }
  return {
    group, all, add, put, sort, anew,
    get count() { return all.reduce((sum, stand) => sum + stand.count, 0) },
    /** Lets time pass, with a wind in metres a second. */
    blow(time: number, wind: { x: number; z: number } | undefined, quake = 0) {
      uniforms.time.value = time
      if (time <= settles) anew()
      const speed = wind ? Math.hypot(wind.x, wind.z) : 0
      const k = speed ? Math.min(0.32, speed * 0.011) / speed : 0
      // In a quake what grows is thrown to and fro about where the wind holds it, by as much as the ground swings.
      const swing = Math.min(QUAKED, quake * 0.08)
      Object.assign(uniforms.sway.value, { x: (wind?.x ?? 0) * k + Math.sin(time * 9) * swing, y: (wind?.z ?? 0) * k + Math.cos(time * 7.3) * swing })
    },
    /** Sets what became of each by its place; it is never made whole again but by reset. */
    mark(to: (kind: K, x: number, z: number) => number) {
      for (const stand of all) for (let i = 0; i < stand.count; i++) {
        const next = to(stand.kind, stand.matrices[i * 16 + 12]!, stand.matrices[i * 16 + 14]!)
        // One that lies already burns away.
        if (stand.state[i] === FELLED) { if (next > WHOLE) stand.state[i] = GONE } else if (next > stand.state[i]!) stand.state[i] = next
      }
      anew()
    },
    /** Knocks over what still stands within a distance of a place, the way something goes. */
    fell(which: (kind: K) => boolean, x: number, z: number, radius: number, goesX: number, goesZ: number) {
      const long = Math.hypot(goesX, goesZ)
      if (!(long > 0) || !Number.isFinite(long)) return 0
      let knocked = 0
      for (const stand of all) if (which(stand.kind)) for (let i = 0; i < stand.count; i++) {
        if (stand.state[i] !== WHOLE || Math.hypot(stand.matrices[i * 16 + 12]! - x, stand.matrices[i * 16 + 14]! - z) > radius) continue
        stand.state[i] = FELLED
        knocked++
        if (!felled.has(stand)) felled.set(stand, new Map())
        felled.get(stand)!.set(i, { axis: new Vector3(goesZ / long, 0, -goesX / long), since: uniforms.time.value })
        settles = uniforms.time.value + LIES_IN + 0.1
      }
      anew()
      return knocked
    },
    /** The one that stands at a place, by its root. */
    find(x: number, z: number): { stand: LabStand<K>; i: number } | null {
      for (const stand of all) for (let i = 0; i < stand.count; i++) {
        if (Math.abs(stand.matrices[i * 16 + 12]! - x) < ROOT && Math.abs(stand.matrices[i * 16 + 14]! - z) < ROOT) return { stand, i }
      }
      return null
    },
    /** Calls with each that stands within so far of a place of the scene, for what may run into it (physics/around.ts). `whatOf` says what a kind is, null for
     * what is walked through, and `trunk` how thick its foot is against its width. */
    roots: (whatOf: (kind: K) => LabRoot['what'] | null, trunk: number) => rootsOf(all, group, whatOf, trunk, anew, (stand, i, goesX, goesZ) => {
      felled.set(stand, (felled.get(stand) ?? new Map()).set(i, { axis: new Vector3(goesZ, 0, -goesX), since: uniforms.time.value }))
      settles = uniforms.time.value + LIES_IN + 0.1
    }),
    dispose() {
      for (const { near, far } of all) for (const mesh of [near, far]) { mesh.geometry.dispose(); mesh.dispose(); (mesh.material as MeshStandardMaterial).dispose() }
    },
    reset() { for (const stand of all) stand.state.fill(WHOLE); felled.clear(); settles = -Infinity; anew() },
  }
}
