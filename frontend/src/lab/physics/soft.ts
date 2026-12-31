import { type BufferGeometry, Matrix4, type Mesh, Vector3 } from 'three'
import type RAPIER from '@dimforge/rapier3d-compat'
import type { LabEngine as Engine, LabSoftBody as SoftBody, LabStuff as Stuff, LabThingOptions } from '../../types/lab/physics'

// Soft things (ADR-0193): cloth is a net of the points of its mesh; jelly is filled with cells, and its mesh is a skin on them. Both are drawn with the page's
// own mesh, whose points follow.

/** Points that move by themselves: more of them, and a phone does not keep up. */
export const MOST_POINTS = 1600
/** How many cells of a jelly lie along its shortest side, and how stiff it is, in swings a second. */
const CELLS = 4
const JELLY = { naturalFrequency: 7, dampingRatio: 0.25 }
/** A cloth weighs this much a square metre, in kilograms. */
export const CLOTH_WEIGHS = 0.35
const MERGE = 1e4

/** The points of a mesh that lie apart, its triangles between them, and which of them each of its own points is. */
export function netOf(geometry: BufferGeometry, place: Matrix4) {
  const p = geometry.attributes.position!
  const known = new Map<string, number>()
  const [points, local, of]: [number[], number[], number[]] = [[], [], []]
  geometry.computeBoundingSphere()
  const fine = MERGE / (geometry.boundingSphere!.radius || 1)
  const v = new Vector3()
  for (let i = 0; i < p.count; i++) {
    const key = [p.getX(i), p.getY(i), p.getZ(i)].map((a) => Math.round(a * fine)).join()
    let at = known.get(key)
    if (at === undefined) {
      known.set(key, (at = points.length / 3))
      local.push(p.getX(i), p.getY(i), p.getZ(i))
      points.push(...v.fromBufferAttribute(p, i).applyMatrix4(place).toArray())
    }
    of.push(at)
  }
  const index = geometry.index ? Array.from(geometry.index.array) : of.map((_v, i) => i)
  const faces: number[] = []
  for (let i = 0; i + 2 < index.length; i += 3) {
    const [a, b, c] = [of[index[i]!]!, of[index[i + 1]!]!, of[index[i + 2]!]!]
    if (a !== b && b !== c && a !== c) faces.push(a, b, c)
  }
  return { points: new Float32Array(points), local, faces: new Uint32Array(faces), of }
}

const area = (points: Float32Array, faces: Uint32Array) => {
  const [a, b, c] = [new Vector3(), new Vector3(), new Vector3()]
  let sum = 0
  for (let i = 0; i < faces.length; i += 3) {
    a.fromArray(points, 3 * faces[i]!); b.fromArray(points, 3 * faces[i + 1]!).sub(a); c.fromArray(points, 3 * faces[i + 2]!).sub(a)
    sum += b.cross(c).length() / 2
  }
  return sum
}

function pinsOf(local: number[], pinned: LabThingOptions['pinned']): number[] {
  if (!pinned) return []
  const low = [Infinity, Infinity, Infinity], high = [-Infinity, -Infinity, -Infinity]
  local.forEach((v, i) => { low[i % 3] = Math.min(low[i % 3]!, v); high[i % 3] = Math.max(high[i % 3]!, v) })
  const edge = (k: number, up: boolean) => (p: number[]) => Math.abs(p[k]! - (up ? high : low)[k]!) < 0.01 * (high[k]! - low[k]!) + 1e-9
  // A cloth that lies flat has its far side for its top.
  const tall = high[1]! - low[1]! > 0.01 * Math.max(high[0]! - low[0]!, high[2]! - low[2]!)
  const top = tall ? edge(1, true) : edge(2, false)
  const sides = { top, left: edge(0, false), right: edge(0, true), corners: (p: number[]) => (tall ? edge(1, true)(p) : edge(2, false)(p) || edge(2, true)(p)) && (edge(0, false)(p) || edge(0, true)(p)) }
  const holds = typeof pinned === 'function' ? (p: number[]) => pinned(p[0]!, p[1]!, p[2]!) : (sides[pinned] ?? top)
  const pins: number[] = []
  for (let i = 0; i < local.length / 3; i++) if (holds(local.slice(3 * i, 3 * i + 3))) pins.push(i)
  return pins
}


/** Which mesh the points of a shape follow: two flags made of one shape would each pull it their way. */
const owners = new WeakMap<BufferGeometry, Mesh>()

/** Makes a mesh soft in a world, or says why not. */
export function softOf(R: Engine, world: RAPIER.World, mesh: Mesh, stuff: Stuff, options: LabThingOptions, metre: number, cloth: boolean, holder: RAPIER.RigidBody | null): SoftBody | string {
  mesh.updateWorldMatrix(true, false)
  if ((owners.get(mesh.geometry) ?? mesh) !== mesh) mesh.geometry = mesh.geometry.clone()
  const geometry = mesh.geometry
  owners.set(geometry, mesh)
  const position = geometry.attributes.position!
  const first = (position.array as Float32Array).slice()
  const net = netOf(geometry, mesh.matrixWorld)
  const count = net.points.length / 3
  if (count > MOST_POINTS) return `a soft thing has ${count} points, at most ${MOST_POINTS} can move`
  geometry.computeBoundingBox()
  const size = geometry.boundingBox!.getSize(new Vector3()).multiply(mesh.getWorldScale(new Vector3()))
  const large = Math.max(size.x, size.y, size.z)
  let desc: RAPIER.SoftBodyDesc | null
  let weight: number
  const pins = cloth ? pinsOf(net.local, options.pinned) : []
  if (cloth) {
    weight = options.weight ?? (area(net.points, net.faces) / metre ** 2) * CLOTH_WEIGHS * (stuff.dense / 300)
    desc = R.SoftBodyDesc.trimesh(net.points, net.faces)
    desc?.setShapeMatching(false).setPinnedParticles(holder ? [] : pins).setParticleRadius(Math.max(0.006 * large, 0.004 * metre)).setLinearDamping(0.15)
  } else {
    const thin = Math.max(Math.min(size.x, size.y, size.z), large / 6)
    desc = R.SoftBodyDesc.volumetric(net.points, net.faces, thin / CELLS, true)
    weight = options.weight ?? (stuff.dense * volumeOf(net.points, net.faces)) / metre ** 3
    desc?.setSoftness(JELLY.naturalFrequency, JELLY.dampingRatio)
  }
  if (!desc || !(weight > 0)) return 'a soft thing needs a mesh: a plane of many squares for cloth, a closed shape for jelly'
  desc.setMass(weight)
  desc.setSurfaceCollider(R.ColliderDesc.ball(1).setFriction(options.grip ?? stuff.grip).setRestitution(options.bounce ?? stuff.bounce))
  const body = world.createSoftBody(desc)
  if (holder) for (const i of pins) body.attachParticle(i, holder)
  // A jelly has more meshes than one; the skin is the one with the points of the page's own.
  const skin = cloth ? -1 : Array.from({ length: body.numMeshes() }, (_v, i) => i).find((i) => body.isMeshSkinned(i)) ?? -1
  const pointsNow = () => (skin < 0 ? body.particlePositions() : body.meshVertices(skin))
  let now = pointsNow()
  let was = now
  let still = false
  const normals = new Float32Array(net.points.length)
  const [a, b, c, n, v] = [new Vector3(), new Vector3(), new Vector3(), new Vector3(), new Vector3()]
  const inverse = new Matrix4()
  mesh.frustumCulled = false
  const each = body.numParticles()
  const pushed = new Float32Array(each * 3)
  const shove = () => {
    for (let i = 0; i < each; i++) {
      const [x, y, z] = [pushed[3 * i]!, pushed[3 * i + 1]!, pushed[3 * i + 2]!]
      if (x || y || z) body.applyParticleImpulse(i, { x, y, z }, true)
    }
  }
  return {
    body, weight, sheet: cloth,
    blow(wind, dense, unit, dt) {
      const speeds = body.particleVelocities()
      const at = body.particlePositions()
      pushed.fill(0)
      for (let i = 0; i < net.faces.length; i += 3) {
        const [p, q, r] = [3 * net.faces[i]!, 3 * net.faces[i + 1]!, 3 * net.faces[i + 2]!]
        a.fromArray(at, p); b.fromArray(at, q).sub(a); c.fromArray(at, r).sub(a)
        n.crossVectors(b, c)
        const twice = n.length()
        if (!(twice > 0)) continue
        n.divideScalar(twice)
        v.set(wind.x - (speeds[p]! + speeds[q]! + speeds[r]!) / 3, wind.y - (speeds[p + 1]! + speeds[q + 1]! + speeds[r + 1]!) / 3, wind.z - (speeds[p + 2]! + speeds[q + 2]! + speeds[r + 2]!) / 3)
        // Air pushes a surface along its normal, by the square of how fast it meets it; never faster than the air itself goes.
        const meets = v.dot(n)
        const newtons = 0.5 * dense * (twice / 2 / unit ** 2) * Math.abs(meets / unit) * meets
        const most = ((3 * weight) / each) * Math.abs(meets) * 0.5
        const third = (Math.sign(newtons) * Math.min(Math.abs(newtons * dt), most)) / 3
        for (const k of [p, q, r]) { pushed[k]! += n.x * third; pushed[k + 1]! += n.y * third; pushed[k + 2]! += n.z * third }
      }
      shove()
    },
    soak(under, gravity, dense, unit, dt) {
      const at = body.particlePositions()
      const speeds = body.particleVelocities()
      const own = weight / each
      // Cloth is a little lighter than water until it is soaked; a jelly goes by its weight.
      const lift = cloth ? 1.02 : Math.min(4, dense / stuff.dense)
      let wet = 0
      pushed.fill(0)
      for (let i = 0; i < each; i++) {
        const k = 3 * i
        const felt = under(at[k]!, at[k + 2]!)
        if (!felt?.depth || at[k + 1]! > felt.top) continue
        wet++
        const slows = Math.min(0.5, 6 * dt)
        pushed[k] = own * (felt.runX - speeds[k]!) * slows
        pushed[k + 1] = own * (lift * gravity * dt * Math.min(1, (felt.top - at[k + 1]!) / (0.05 * unit)) - speeds[k + 1]! * slows)
        pushed[k + 2] = own * (felt.runZ - speeds[k + 2]!) * slows
      }
      if (wet) shove()
      return wet / each
    },
    // Point by point: what the engine's own applyImpulse gives a soft body is some hundred times what was asked (0.21.0).
    shift(by) {
      const speeds = body.particleVelocities()
      for (let i = 0; i < each; i++) if (!body.isParticlePinned(i)) body.setParticleVelocity(i, v.fromArray(speeds, 3 * i).add(by))
    },
    keep() {
      const sleeps = body.isSleeping()
      if (sleeps && still) return
      still = sleeps
      was = now
      now = pointsNow()
    },
    draw(share) {
      mesh.updateWorldMatrix(true, false)
      inverse.copy(mesh.matrixWorld).invert()
      const points = new Float32Array(now.length)
      for (let i = 0; i < now.length; i++) points[i] = was[i]! + (now[i]! - was[i]!) * share
      for (let i = 0; i < points.length; i += 3) v.fromArray(points, i).applyMatrix4(inverse).toArray(points, i)
      normals.fill(0)
      for (let i = 0; i < net.faces.length; i += 3) {
        const [p, q, r] = [3 * net.faces[i]!, 3 * net.faces[i + 1]!, 3 * net.faces[i + 2]!]
        a.fromArray(points, p); b.fromArray(points, q).sub(a); c.fromArray(points, r).sub(a)
        n.crossVectors(b, c)
        for (const k of [p, q, r]) { normals[k]! += n.x; normals[k + 1]! += n.y; normals[k + 2]! += n.z }
      }
      const normal = geometry.attributes.normal
      net.of.forEach((k, i) => {
        position.setXYZ(i, points[3 * k]!, points[3 * k + 1]!, points[3 * k + 2]!)
        n.fromArray(normals, 3 * k).normalize()
        normal?.setXYZ(i, n.x, n.y, n.z)
      })
      position.needsUpdate = true
      if (normal) normal.needsUpdate = true
    },
    restore() {
      ;(position.array as Float32Array).set(first)
      position.needsUpdate = true
      geometry.computeVertexNormals()
    },
  }
}

function volumeOf(points: Float32Array, faces: Uint32Array): number {
  const [a, b, c] = [new Vector3(), new Vector3(), new Vector3()]
  let sum = 0
  for (let i = 0; i < faces.length; i += 3) {
    a.fromArray(points, 3 * faces[i]!); b.fromArray(points, 3 * faces[i + 1]!); c.fromArray(points, 3 * faces[i + 2]!)
    sum += a.dot(b.cross(c)) / 6
  }
  return Math.abs(sum)
}
