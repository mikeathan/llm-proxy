import { type BufferGeometry, type Color, DynamicDrawUsage, Group, InstancedBufferAttribute, InstancedMesh, Matrix4, MeshStandardMaterial, type Object3D, type PerspectiveCamera, Vector3 } from 'three'
import type { LabPlantShapes, LabStand } from '../../types/labLand'
import { noisePicture } from '../noise'

// Many copies of a few shapes that stand about: trees, stones, houses. Each shape is one for near and one for far, and which a copy is drawn with follows the
// camera; those behind it are not drawn at all.

/** So little of the way to what is looked at has the camera to move before they are sorted anew. */
const MOVED = 0.04
/** As the cosine of the angle from where the camera looks: beyond this nothing is seen, with room for a turn of it before the next sorting. */
const BESIDE = 0.35
export const WHOLE = 0, CHARRED = 1, GONE = 2, FALLEN = 3, FELLED = 4
/** A felled tree lies down in so many seconds, not quite flat. */
const LIES_IN = 1.3
const LIES = 1.42
/** What is left of the height of a house that was hit hard. */
const STUMP = 0.28

/** Wood is no colour of its copy, but it burns with it. */
const COLOUR = `
#include <color_vertex>
{ float alive = mix(0.12, 1.0, smoothstep(0.012, 0.04, max(instanceColor.r, max(instanceColor.g, instanceColor.b))));
  vColor.rgb = color * mix(vec3(alive), instanceColor.rgb, own); }`
/** A plant bends with the wind, whichever way it is turned. One that stands before what is looked at, or at the camera, draws in its height: little by
 * little, as the view turns, or the woods would blink. The leaves of a crown end raggedly where it is seen from the side. */
const VERTEX = `
#include <begin_vertex>
{ vLeaf = position; vLeafy = leaf;
  vec3 root = instanceMatrix[3].xyz, from1 = root - eye;
  float high1 = length(instanceMatrix[1].xyz), long1 = max(1e-5, distance(aim, eye));
  if (leaf > -1.5) {
    vec3 way1 = (aim - eye) / long1;
    float along = dot(from1, way1);
    float aside = length(from1.xz - way1.xz * along) / (0.3 * along + 0.45 * high1);
    float over = smoothstep(-0.2, 0.0, (from1.y + high1 - way1.y * along) / max(along, high1));
    float before = clears * step(0.0, along) * (1.0 - smoothstep(0.7, 0.85, along / long1)) * over * (1.0 - smoothstep(0.95, 1.1, aside));
    before = max(before, 1.0 - smoothstep(1.0, 1.15, length(from1) / high1));
    if (leaf > -0.5) {
      float bends = position.y * position.y * (0.35 + 0.65 * leaf);
      vec2 blown = sway * (0.6 + 0.4 * sin(time * 1.3 + root.x * 0.31 + root.z * 0.23)) + 0.006 * leaf * vec2(sin(time * 2.3 + root.x + position.x * 9.0), cos(time * 1.9 + root.z + position.z * 9.0));
      transformed.x += dot(blown, normalize(instanceMatrix[0].xz)) * bends;
      transformed.z += dot(blown, normalize(instanceMatrix[2].xz)) * bends;
    }
    transformed *= 1.0 - before;
  } }`
const FRAGMENT = `#include <color_fragment>
  if (vLeafy > 0.05) {
    vec4 l = texture2D(grain, vLeaf.xy * 1.9 + vLeaf.zx * 1.1);
    vec4 k = texture2D(grain, vLeaf.zy * 3.7 + 0.3);
    if (vLeafy > 0.9 && abs(dot(normalize(vNormal), normalize(vViewPosition))) < 0.62 * (l.g * 1.7 - 0.45)) discard;
    diffuseColor.rgb *= 0.55 + 0.95 * mix(l.g, k.g, 0.5);
  }`

function matter(uniforms: object, double: boolean) {
  const material = new MeshStandardMaterial({ vertexColors: true, roughness: 0.9, side: double ? 2 : 0 })
  material.onBeforeCompile = (s) => {
    Object.assign(s.uniforms, uniforms)
    s.vertexShader = s.vertexShader.replace('#include <common>', '#include <common>\nattribute float leaf; attribute float own; uniform vec3 eye; uniform vec3 aim; uniform vec2 sway; uniform float time; uniform float clears; varying vec3 vLeaf; varying float vLeafy;').replace('#include <color_vertex>', COLOUR).replace('#include <begin_vertex>', VERTEX)
    s.fragmentShader = s.fragmentShader.replace('#include <common>', '#include <common>\nuniform sampler2D grain; varying vec3 vLeaf; varying float vLeafy;').replace('#include <color_fragment>', FRAGMENT)
  }
  material.customProgramCacheKey = () => 'lab-stands'
  return material
}


/** `size` is about how wide the scene is; with `clears` nothing hides what is looked at. */
export function standsOf<K extends string>(size: number, clears: boolean) {
  const group = new Group()
  const uniforms = { time: { value: 0 }, sway: { value: { x: 0, y: 0 } }, eye: { value: new Vector3() }, aim: { value: new Vector3() }, grain: { value: noisePicture() }, clears: { value: clears ? 1 : 0 } }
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
      mesh.userData = { shadowed: true, backdrop: true, low: () => {} }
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
  const [eye, aim, off, way] = [uniforms.eye.value, uniforms.aim.value, new Vector3(), new Vector3()]
  const anew = () => { sorted.eye.set(Infinity, 0, 0) }
  const RINGS = 24
  const rings = new Uint16Array(RINGS)
  /** As far as the near shapes reach: counted in rings, which is quicker than putting some thousand in order. */
  function reachOf({ matrices, high }: LabStand<K>, count: number, room: number): number {
    rings.fill(0)
    const step = (size * 3) / RINGS
    for (let i = 0; i < count; i++) {
      const ring = Math.floor(off.fromArray(matrices, i * 16 + 12).distanceTo(eye) / step)
      if (ring < RINGS) rings[ring]!++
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
    blow(time: number, wind: { x: number; z: number } | undefined) {
      uniforms.time.value = time
      if (time <= settles) anew()
      const speed = wind ? Math.hypot(wind.x, wind.z) : 0
      const k = speed ? Math.min(0.32, speed * 0.011) / speed : 0
      Object.assign(uniforms.sway.value, { x: (wind?.x ?? 0) * k, y: (wind?.z ?? 0) * k })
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
    reset() { for (const stand of all) stand.state.fill(WHOLE); felled.clear(); settles = -Infinity; anew() },
  }
}
