import { DynamicDrawUsage, IcosahedronGeometry, InstancedBufferAttribute, InstancedMesh, Matrix4, MeshStandardMaterial, Quaternion, Vector3 } from 'three'
import type { LabClot, LabClotsAround } from '../../types/lab/burst'
import { HEAT_GLSL } from '../looks/heat'

// The solid pieces a burst throws out: each flies its own arc, drawn out along its way as the eye sees it, lands, and lies there while it cools. They are not
// things of fx.world: hundreds at a time would be too much for it, and nobody follows a single one.

/** Seconds of its way a piece in the air is drawn over, and the most times its own length. */
const SHUTTER = 0.045
const LONGEST = 6
/** What is left of its speed when it strikes the ground, and how slow, against a second of its fall, it stays. */
const BOUNCES = 0.28
const STAYS = 0.25
/** So much of it lies above the ground. */
const LIES = 0.35
const UP = new Vector3(0, 1, 0)

interface Flying extends LabClot { heat: number; cools: number; lies: boolean; turn: Quaternion }

/** `sank` is told where one fell into water. */
export function clotsOf(most: number, color: string, cools: number, sank: (x: number, y: number, z: number, radius: number) => void) {
  const geometry = new IcosahedronGeometry(1, 0)
  const warm = new InstancedBufferAttribute(new Float32Array(most), 1)
  warm.setUsage(DynamicDrawUsage)
  geometry.setAttribute('warm', warm)
  const material = new MeshStandardMaterial({ color, roughness: 0.95, flatShading: true })
  material.onBeforeCompile = (s) => {
    s.vertexShader = s.vertexShader.replace('#include <common>', '#include <common>\nattribute float warm; varying float vWarm;').replace('#include <begin_vertex>', '#include <begin_vertex>\nvWarm = warm;')
    s.fragmentShader = s.fragmentShader.replace('#include <common>', `#include <common>\nvarying float vWarm;\n${HEAT_GLSL}`)
      .replace('#include <color_fragment>', '#include <color_fragment>\n  diffuseColor.rgb *= ownColour(vWarm);').replace('#include <emissivemap_fragment>', '#include <emissivemap_fragment>\n  totalEmissiveRadiance += heatColour(vWarm);')
  }
  material.customProgramCacheKey = () => 'lab-clots'
  const mesh = new InstancedMesh(geometry, material, most)
  mesh.instanceMatrix.setUsage(DynamicDrawUsage)
  mesh.frustumCulled = false
  mesh.count = 0
  // Its shapes are as low as they get.
  mesh.userData = { backdrop: true, shadowed: true, low: () => {} }

  let all: Flying[] = []
  const [m, at, size, way, normal] = [new Matrix4(), new Vector3(), new Vector3(), new Vector3(), new Vector3()]
  const turned = () => new Quaternion(Math.random() - 0.5, Math.random() - 0.5, Math.random() - 0.5, Math.random() - 0.5).normalize()

  function draw() {
    all.forEach((c, i) => {
      const long = c.lies ? 1 : Math.min(LONGEST, 1 + (Math.hypot(c.vx, c.vy, c.vz) * SHUTTER) / c.radius)
      if (!c.lies) c.turn.setFromUnitVectors(UP, way.set(c.vx, c.vy, c.vz).normalize())
      // Drawn out it is as much thinner.
      const thin = c.radius / Math.sqrt(long)
      mesh.setMatrixAt(i, m.compose(at.set(c.x, c.y, c.z), c.turn, size.set(thin, c.radius * long, thin)))
      warm.setX(i, c.heat)
    })
    mesh.count = all.length
    mesh.instanceMatrix.needsUpdate = warm.needsUpdate = true
  }
  /** Meets the side of something: springs back from it, along x or z as it came in. */
  function rebound(c: Flying, y: number, dt: number, within: NonNullable<LabClotsAround['within']>) {
    const [x, z] = [c.x - c.vx * dt, c.z - c.vz * dt]
    // What begins inside something, as in a barrel, has to get out of it first.
    if (within(x, y, z)) return
    const across = within(c.x, y, z)
    if (across) { c.x = x; c.vx *= -BOUNCES }
    if (!across || within(x, y, c.z)) { c.z = z; c.vz *= -BOUNCES }
  }
  /** Strikes the ground: springs off it by its slope, or stays. */
  function strike(c: Flying, floor: number, { gravity, groundAt, landsOn }: LabClotsAround) {
    const e = c.radius * 2
    const at = (x: number, z: number) => landsOn?.(x, z, floor + e) ?? groundAt(x, z)
    normal.set(at(c.x - e, c.z) - at(c.x + e, c.z), 2 * e, at(c.x, c.z - e) - at(c.x, c.z + e)).normalize()
    way.set(c.vx, c.vy, c.vz)
    const into = way.dot(normal)
    way.addScaledVector(normal, -into).multiplyScalar(0.5).addScaledVector(normal, Math.max(0, -into) * BOUNCES)
    c.y = floor + c.radius * LIES
    if (way.length() < STAYS * gravity) {
      c.lies = true
      c.turn = turned()
      return
    }
    ;[c.vx, c.vy, c.vz] = [way.x, way.y, way.z]
  }
  return {
    mesh,
    get flying() { return all.some((c) => !c.lies) },
    throw(clot: LabClot) {
      // When there is no room the oldest go.
      if (all.length >= most) all.shift()
      all.push({ ...clot, heat: cools ? 1 : 0, cools: cools * (0.6 + Math.random() * 0.8), lies: false, turn: new Quaternion() })
    },
    step(dt: number, around: LabClotsAround) {
      if (!all.some((c) => !c.lies || c.heat > 0)) return
      const { gravity, groundAt, waterAt, landsOn, within } = around
      all = all.filter((c) => {
        if (c.heat > 0) c.heat = Math.max(0, c.heat - dt / c.cools)
        if (c.lies) return true
        c.x += c.vx * dt
        c.y += c.vy * dt - 0.5 * gravity * dt * dt
        c.z += c.vz * dt
        c.vy -= gravity * dt
        const water = waterAt(c.x, c.z)
        if (water !== null && c.y < water) { sank(c.x, water, c.z, c.radius); return false }
        // One that has just gone into the ground is set on it below, and is not to be set on it within a wall.
        const y = Math.max(c.y, groundAt(c.x, c.z) + c.radius * LIES)
        if (within?.(c.x, y, c.z)) rebound(c, y, dt, within)
        const floor = landsOn?.(c.x, c.z, c.y - Math.min(0, c.vy) * dt + c.radius) ?? groundAt(c.x, c.z)
        if (c.vy < 0 && c.y < floor + c.radius * LIES) strike(c, floor, around)
        return true
      })
      draw()
    },
    clear() { all = []; draw() },
  }
}
