import { Color, DynamicDrawUsage, Group, InstancedBufferAttribute, InstancedMesh, Matrix4, MeshStandardMaterial, type Object3D, type PerspectiveCamera, Quaternion, Vector3 } from 'three'
import { randomOf } from '../city/invent'
import { noisePicture } from '../noise'
import type { LabLandPlan, LabPlant } from '../../types/labLand'
import { CLIMATES } from './climates'
import { shapesOf } from './shapes'

// Trees, stones and grass on the land. Each has a shape for near and one for far, and which it is drawn with follows the camera; fewer are drawn on a phone and
// where the pictures come too slowly. Nothing stands where the page's own things do, or between the camera and what it looks at.

/** The most that stand, also beyond a town, where they are small, and the most drawn with their near shape. */
const MOST = { trees: 4200, beyond: 2600, rocks: 420, tufts: 2600 }
const NEAR = { trees: 260, rocks: 90, tufts: 700 }
const FEW = 0.42
/** Trees and stones stand out to here, grass to here, in sizes; most of them near. */
const TREES_TO = 5
const TUFTS_TO = 0.75
/** The share of the trees and stones that stand about as near as the grass. */
const NEARBY = 0.3
const STEEP = 0.24
/** So little of the way to what is looked at has the camera to move before they are sorted anew. */
const MOVED = 0.04
/** Wood is no colour of its copy, but it burns with it. */
const LEAF_COLOUR = `
#include <color_vertex>
{ float alive = mix(0.12, 1.0, smoothstep(0.012, 0.04, max(instanceColor.r, max(instanceColor.g, instanceColor.b))));
  vColor.rgb = color * mix(vec3(alive), instanceColor.rgb, own); }`
/** A plant bends with the wind, whichever way it is turned. One that stands before what is looked at, or at the camera, draws in its height: little by
 * little, as the view turns, or the woods would blink. The leaves of a crown end raggedly where it is seen from the side. */
const LEAF_VERTEX = `
#include <begin_vertex>
{ vLeaf = position; vLeafy = leaf;
  vec3 root = instanceMatrix[3].xyz, from1 = root - eye;
  float high1 = length(instanceMatrix[1].xyz), long1 = max(1e-5, distance(aim, eye));
  vec3 way1 = (aim - eye) / long1;
  float along = dot(from1, way1);
  float aside = length(from1.xz - way1.xz * along) / (0.3 * along + 0.45 * high1);
  float over = smoothstep(-0.2, 0.0, (from1.y + high1 - way1.y * along) / max(along, high1));
  float before = step(0.0, along) * (1.0 - smoothstep(0.7, 0.85, along / long1)) * over * (1.0 - smoothstep(0.95, 1.1, aside));
  before = max(before, 1.0 - smoothstep(1.0, 1.15, length(from1) / high1));
  if (leaf > -0.5) {
    float bends = position.y * position.y * (0.35 + 0.65 * leaf);
    vec2 blown = sway * (0.6 + 0.4 * sin(time * 1.3 + root.x * 0.31 + root.z * 0.23)) + 0.006 * leaf * vec2(sin(time * 2.3 + root.x + position.x * 9.0), cos(time * 1.9 + root.z + position.z * 9.0));
    transformed.x += dot(blown, normalize(instanceMatrix[0].xz)) * bends;
    transformed.z += dot(blown, normalize(instanceMatrix[2].xz)) * bends;
  }
  transformed *= 1.0 - before; }`
const LEAF_FRAGMENT = `#include <color_fragment>
  if (vLeafy > 0.05) {
    vec4 l = texture2D(grain, vLeaf.xy * 1.9 + vLeaf.zx * 1.1);
    vec4 k = texture2D(grain, vLeaf.zy * 3.7 + 0.3);
    if (vLeafy > 0.9 && abs(dot(normalize(vNormal), normalize(vViewPosition))) < 0.62 * (l.g * 1.7 - 0.45)) discard;
    diffuseColor.rgb *= 0.55 + 0.95 * mix(l.g, k.g, 0.5);
  }`

interface Placed { kind: LabPlant; count: number; matrices: Float32Array; colors: Float32Array; burnt: Uint8Array; near: InstancedMesh; far: InstancedMesh; most: number }
type Land = { heightAt(x: number, z: number): number; slopeAt(x: number, z: number): number }

function leaves(material: MeshStandardMaterial, uniforms: object, name: string) {
  material.onBeforeCompile = (s) => {
    Object.assign(s.uniforms, uniforms)
    s.vertexShader = s.vertexShader.replace('#include <common>', '#include <common>\nattribute float leaf; attribute float own; uniform vec3 eye; uniform vec3 aim; uniform vec2 sway; uniform float time; varying vec3 vLeaf; varying float vLeafy;').replace('#include <color_vertex>', LEAF_COLOUR).replace('#include <begin_vertex>', LEAF_VERTEX)
    s.fragmentShader = s.fragmentShader.replace('#include <common>', '#include <common>\nuniform sampler2D grain; varying vec3 vLeaf; varying float vLeafy;').replace('#include <color_fragment>', LEAF_FRAGMENT)
  }
  material.customProgramCacheKey = () => name
  return material
}

export function plantsOf(plan: LabLandPlan, few: boolean, woods: (x: number, z: number) => number) {
  const { size, level, treeHeight } = plan
  const climate = CLIMATES[plan.climate]
  const group = new Group()
  const share = few ? FEW : 1
  const wind = { time: { value: 0 }, sway: { value: { x: 0, y: 0 } }, eye: { value: new Vector3() }, aim: { value: new Vector3() }, grain: { value: noisePicture() } }
  const all: Placed[] = []
  const add = (kind: LabPlant, count: number, most: number) => {
    if (count < 1) return
    const shapes = shapesOf(kind)
    const material = leaves(new MeshStandardMaterial({ vertexColors: true, roughness: kind === 'rock' ? 0.94 : 0.88, side: kind === 'palm' || kind === 'tuft' ? 2 : 0 }), wind, 'lab-plants')
    const made = [shapes.near, shapes.far].map((shape, i) => {
      const mesh = new InstancedMesh(shape, material, i ? count : Math.min(count, most))
      mesh.instanceColor = new InstancedBufferAttribute(new Float32Array(mesh.count * 3).fill(1), 3)
      for (const a of [mesh.instanceMatrix, mesh.instanceColor]) a.setUsage(DynamicDrawUsage)
      mesh.count = 0
      mesh.frustumCulled = false
      mesh.castShadow = kind !== 'tuft' && !i
      mesh.receiveShadow = true
      mesh.userData = { shadowed: true, backdrop: true, low: () => {} }
      // A ray for what is pointed at need not try some thousand leaves.
      mesh.raycast = () => {}
      group.add(mesh)
      return mesh
    })
    const [near, far] = [made[0]!, made[1]!]
    all.push({ kind, count: 0, matrices: new Float32Array(count * 16), colors: new Float32Array(count * 3), burnt: new Uint8Array(count), near, far, most: Math.min(count, most) })
  }
  for (const [kind, part] of climate.plants) add(kind, Math.round((plan.town ? MOST.beyond : MOST.trees) * share * part * Math.min(1, plan.trees * 1.6) * climate.grows), Math.ceil(NEAR.trees * share * part))
  add('rock', Math.round(MOST.rocks * share * plan.rocks), Math.ceil(NEAR.rocks * share))
  if (climate.grows) add('tuft', Math.round(MOST.tufts * share * plan.grass * (climate.tufts ?? 1) * Math.min(1, climate.grows * 1.5)), Math.ceil(NEAR.tufts * share))

  /** Stands them on the land; `taken` says where something of the page is. */
  function plant(land: Land, taken: (x: number, z: number, wide: number) => boolean) {
    const random = randomOf(plan.seed + 31)
    const [m, q, up, at, scale, tint] = [new Matrix4(), new Quaternion(), new Vector3(0, 1, 0), new Vector3(), new Vector3(), new Color()]
    const dry = (y: number) => level === null || y > level + 0.022 * size
    const suits = (kind: LabPlant, x: number, z: number, y: number) => {
      const wide = kind === 'tuft' ? 0.02 * treeHeight : kind === 'rock' ? 0.1 * treeHeight : 0.34 * treeHeight
      if (!plan.allows(x, z) || !dry(y) || taken(x, z, wide)) return false
      if (kind === 'rock') return true
      return land.slopeAt(x, z) < STEEP && y / size < climate.snowline + (plan.climate === 'snow' ? 1 : 0.02)
    }
    for (const kind of all) {
      const isTree = kind.kind !== 'rock' && kind.kind !== 'tuft'
      const [room, reach] = [kind.matrices.length / 16, kind.kind === 'tuft' ? TUFTS_TO : TREES_TO]
      const colours = isTree ? (kind.kind === 'conifer' ? climate.needles : null) ?? climate.leaves : [kind.kind === 'rock' ? plan.colors.rock ?? climate.rock : climate.tuft]
      kind.count = 0
      for (let tries = 0; tries < room * 7 && kind.count < room; tries++) {
        // Even near the scene, and ever thinner beyond it.
        const near = kind.kind === 'tuft' || random() < NEARBY
        const [far, turn] = [plan.town * 0.9 + size * (near ? TUFTS_TO * Math.sqrt(random()) : TUFTS_TO + (reach - TUFTS_TO) * random() ** 1.4), random() * Math.PI * 2]
        const [x, z] = [Math.cos(turn) * far, Math.sin(turn) * far]
        // Inside the square a few stand alone; the woods are beyond.
        const thick = isTree ? Math.max(woods(x, z), 0.05 * plan.trees) * (Math.max(Math.abs(x), Math.abs(z)) < size * 0.5 ? 0.3 : 1) : 1
        if (random() > thick) continue
        const y = land.heightAt(x, z)
        if (!suits(kind.kind, x, z, y)) continue
        const i = kind.count++
        const wide = kind.kind === 'tuft' ? treeHeight * 0.07 * (0.6 + 0.8 * random()) : kind.kind === 'rock' ? treeHeight * (0.05 + 0.3 * random() ** 4) : treeHeight * (0.62 + 0.62 * random())
        scale.set(wide * (0.85 + 0.3 * random()), wide, wide * (0.85 + 0.3 * random()))
        m.compose(at.set(x, y - wide * (isTree ? 0.015 : 0.05), z), q.setFromAxisAngle(up, random() * 6.283), scale).toArray(kind.matrices, i * 16)
        tint.set(colours[Math.floor(random() * colours.length)]!).offsetHSL((random() - 0.5) * 0.03, (random() - 0.5) * 0.12, (random() - 0.5) * 0.07).toArray(kind.colors, i * 3)
      }
    }
    sorted.eye.set(Infinity, 0, 0)
  }

  const sorted = { eye: new Vector3(Infinity, 0, 0), aim: new Vector3(), quality: 1 }
  const [eye, aim, off] = [wind.eye.value, wind.aim.value, new Vector3()]
  /** Gives each the shape for how far off it is. */
  function sort(camera: PerspectiveCamera, target: Vector3, parent: Object3D, quality: number) {
    parent.worldToLocal(eye.setFromMatrixPosition(camera.matrixWorld))
    parent.worldToLocal(aim.copy(target))
    const long = Math.max(1e-6, eye.distanceTo(aim))
    if (quality === sorted.quality && eye.distanceTo(sorted.eye) < MOVED * long && aim.distanceTo(sorted.aim) < MOVED * long) return
    sorted.eye.copy(eye)
    sorted.aim.copy(aim)
    sorted.quality = quality
    for (const kind of all) {
      const { matrices, near, far } = kind
      const [count, room] = [Math.floor(kind.count * quality), Math.floor(kind.most * quality)]
      // As far as the near ones reach when they stand evenly: counted in rings, which is quicker than putting some thousand in order.
      const limit = reachOf(kind, count, room)
      let [n, f] = [0, 0]
      for (let i = 0; i < count; i++) {
        if (kind.burnt[i] === 2) continue
        off.fromArray(matrices, i * 16 + 12).sub(eye)
        const isNear = n < room && off.length() < limit
        const mesh = isNear ? near : far
        const k = isNear ? n++ : f++
        for (let e = 0; e < 16; e++) mesh.instanceMatrix.array[k * 16 + e] = matrices[i * 16 + e]!
        const dark = kind.burnt[i] ? 0.09 : 1
        for (let e = 0; e < 3; e++) mesh.instanceColor!.array[k * 3 + e] = kind.colors[i * 3 + e]! * dark
      }
      for (const [mesh, drawn] of [[near, n], [far, f]] as const) {
        mesh.count = drawn
        mesh.visible = drawn > 0
        for (const a of [mesh.instanceMatrix, mesh.instanceColor!]) { a.clearUpdateRanges(); a.addUpdateRange(0, drawn * a.itemSize); a.needsUpdate = true }
      }
    }
  }
  const RINGS = 24
  const rings = new Uint16Array(RINGS)
  function reachOf({ matrices }: Placed, count: number, room: number): number {
    rings.fill(0)
    const step = (size * 3) / RINGS
    for (let i = 0; i < count; i++) {
      const ring = Math.floor(off.fromArray(matrices, i * 16 + 12).distanceTo(eye) / step)
      if (ring < RINGS) rings[ring]!++
    }
    let sum = 0
    for (let r = 0; r < RINGS; r++) { sum += rings[r]!; if (sum > room) return (r + 0.5) * step }
    return RINGS * step
  }
  return {
    group, plant, sort, wind,
    get count() { return all.reduce((sum, kind) => sum + kind.count, 0) },
    /** Burns what stands within a distance of a place: near the middle nothing is left of it. */
    burn(x: number, z: number, radius: number, power = 1) {
      for (const kind of all) for (let i = 0; i < kind.count; i++) {
        const hard = power * (1 - Math.hypot(kind.matrices[i * 16 + 12]! - x, kind.matrices[i * 16 + 14]! - z) / radius)
        if (hard <= 0) continue
        kind.burnt[i] = Math.max(kind.burnt[i]!, kind.kind !== 'rock' && (hard > 0.55 || kind.kind === 'tuft') ? 2 : 1)
      }
      sorted.eye.set(Infinity, 0, 0)
    },
    reset() {
      for (const kind of all) kind.burnt.fill(0)
      sorted.eye.set(Infinity, 0, 0)
    },
  }
}
