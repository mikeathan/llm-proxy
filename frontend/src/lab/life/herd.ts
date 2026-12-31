import { BufferAttribute, Color, DynamicDrawUsage, InstancedBufferAttribute, InstancedMesh, MeshStandardMaterial } from 'three'
import type { LabBeing, LabHerd, LabMember } from '../../types/lab/life'
import { randomOf } from '../city/invent'
import { noisePicture } from '../looks/noise'
import { bodyOf, COATS, GAIT } from './bodies'

// Some of one kind (ADR-0196), drawn at once: for each the picture card is told its place, how far it is in its step and how hard it goes, and it moves the
// limbs by that. A crowd is one call and a few numbers a head.

const VERTEX = `
#include <begin_vertex>
{ float hard = gait.y, phase = gait.x;
  float turn1 = joint.z * hard * sin(phase + joint.w) + moves.x * gait.w * 0.92 + moves.x * 0.02 * sin(time * 0.9 + gait.z * 40.0);
  float c1 = cos(turn1), s1 = sin(turn1);
  vec2 from1 = transformed.xy - joint.xy;
  transformed.xy = joint.xy + vec2(c1 * from1.x - s1 * from1.y, s1 * from1.x + c1 * from1.y);
  if (moves.y != 0.0) { float beat = (0.62 * sin(phase * 2.0) + 0.12) * hard + 0.1; transformed.y += abs(position.z) * beat; transformed.z *= 1.0 - 0.18 * abs(beat); }
  transformed.y += 0.022 * hard * abs(sin(phase)) * step(0.001, position.y);
  vBody = position; vPart = paint.a; vOne = gait.z; }`
const COLOUR = `
#include <color_vertex>
{ vec3 legs1 = gait.z < 0.35 ? vec3(0.025, 0.032, 0.055) : gait.z < 0.6 ? vec3(0.02, 0.02, 0.022) : gait.z < 0.8 ? vec3(0.16, 0.12, 0.075) : vec3(0.09, 0.095, 0.1);
  float s2 = fract(gait.z * 7.31), h2 = fract(gait.z * 13.7);
  vec3 skin1 = mix(vec3(0.62, 0.36, 0.24), vec3(0.09, 0.04, 0.022), s2 * s2);
  vec3 hair1 = h2 < 0.45 ? vec3(0.018, 0.013, 0.01) : h2 < 0.75 ? vec3(0.075, 0.04, 0.02) : h2 < 0.9 ? vec3(0.32, 0.2, 0.08) : vec3(0.38, 0.37, 0.36);
  vec3 of1 = paint.a < 0.5 ? vec3(1.0) : paint.a < 1.5 ? instanceColor.rgb : paint.a < 2.5 ? legs1 : paint.a < 3.5 ? skin1 : hair1;
  vColor.rgb = paint.rgb * of1; }`
const SPOTS = `#include <color_fragment>
  if (spots > 0.0 && vPart > 0.5 && vPart < 1.5) {
    float at1 = texture2D(grain, vBody.xy * 0.42 + vOne * 5.0).r * 0.6 + texture2D(grain, vBody.zy * 0.5 + vOne * 3.0).r * 0.4;
    diffuseColor.rgb = mix(diffuseColor.rgb, spot * (0.5 + 0.5 * vColor.g), smoothstep(0.49, 0.515, at1) * step(vOne, spots * 1.6));
  }`

export function herdOf(kind: LabBeing, count: number, metre: number, seed: number): LabHerd {
  const random = randomOf(seed + 77)
  const { colors, spots, spot } = COATS[kind]
  const { step } = GAIT[kind]
  const geometry = bodyOf(kind)
  const gait = new InstancedBufferAttribute(new Float32Array(count * 4), 4)
  gait.setUsage(DynamicDrawUsage)
  geometry.setAttribute('gait', gait)
  geometry.setAttribute('color', new BufferAttribute(new Float32Array(geometry.attributes.position!.count * 3).fill(1), 3))
  const uniforms = { time: { value: 0 }, grain: { value: noisePicture() }, spots: { value: spots }, spot: { value: new Color(spot) } }
  const material = new MeshStandardMaterial({ vertexColors: true, roughness: 0.9 })
  material.onBeforeCompile = (s) => {
    Object.assign(s.uniforms, uniforms)
    s.vertexShader = s.vertexShader.replace('#include <common>', '#include <common>\nattribute vec4 gait; attribute vec4 joint; attribute vec4 paint; attribute vec2 moves; uniform float time; varying vec3 vBody; varying float vPart; varying float vOne;')
      .replace('#include <begin_vertex>', VERTEX).replace('#include <color_vertex>', COLOUR)
    s.fragmentShader = s.fragmentShader.replace('#include <common>', '#include <common>\nuniform sampler2D grain; uniform float spots; uniform vec3 spot; varying vec3 vBody; varying float vPart; varying float vOne;').replace('#include <color_fragment>', SPOTS)
  }
  material.customProgramCacheKey = () => 'lab-herd'
  const mesh = new InstancedMesh(geometry, material, count)
  mesh.instanceMatrix.setUsage(DynamicDrawUsage)
  mesh.frustumCulled = false
  mesh.castShadow = mesh.receiveShadow = true
  mesh.userData = { shadowed: true, backdrop: true, low: () => {} }
  const paint = new Color()
  const [size, phase] = [new Float32Array(count), new Float32Array(count)]
  const members = Array.from({ length: count }, (_v, i): LabMember => {
    mesh.setColorAt(i, paint.set(colors[Math.floor(random() * colors.length)]!).offsetHSL((random() - 0.5) * 0.02, (random() - 0.5) * 0.08, (random() - 0.5) * 0.06))
    size[i] = metre * (0.9 + 0.17 * random())
    phase[i] = random() * 6.28
    gait.setZ(i, random())
    return { x: 0, y: 0, z: 0, turn: 0, speed: 0, bows: 0, gone: false }
  })
  const a = mesh.instanceMatrix.array
  function show(dt: number) {
    uniforms.time.value += dt
    let any = false
    members.forEach((m, i) => {
      const k = m.gone ? 0 : size[i]!
      any ||= !m.gone
      phase[i] = (phase[i]! + (m.speed * dt * 2 * Math.PI) / (step * size[i]!)) % (2 * Math.PI)
      gait.setX(i, phase[i]!)
      // The step grows with the speed, and stops with it.
      const hard = Math.min(1.45, m.speed / (GAIT[kind].walks * metre))
      gait.setY(i, gait.getY(i) + (hard - gait.getY(i)) * Math.min(1, dt * 6))
      gait.setW(i, m.bows)
      const [c, s] = [Math.cos(m.turn) * k, Math.sin(m.turn) * k]
      // One who is down lies back, head away from the way they faced, a hand's breadth off the ground.
      const [up, over] = [Math.cos((m.down ?? 0) * Math.PI / 2), Math.sin((m.down ?? 0) * Math.PI / 2)]
      a.set([c * up, over * k, -s * up, 0, -c * over, up * k, s * over, 0, s, 0, c, 0, m.x, m.y + over * 0.15 * k, m.z, 1], i * 16)
    })
    mesh.visible = any
    mesh.instanceMatrix.needsUpdate = gait.needsUpdate = true
  }
  geometry.computeBoundingBox()
  const { min, max } = geometry.boundingBox!
  return { mesh, members, show, room: metre * Math.max(max.x, -min.x, max.z, -min.z), tall: metre * max.y }
}
