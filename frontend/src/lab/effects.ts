import { BackSide, BufferAttribute, Color, DoubleSide, Mesh, type PerspectiveCamera, PlaneGeometry, type Scene, ShaderMaterial, Shape, ShapeGeometry, SphereGeometry, Vector3, type WebGLRenderer } from 'three'
import { makeRig } from '../utils/canvas/sceneEffects'
import { noise, noisePicture, texture } from './noise'
import { particles } from './particles'
import { box, fit, surface } from './surfaces'
import { DRY, shallowWater } from './water'
import type { LabSkyOptions, LabStage, LabWaterOptions, LabWaterSide } from '../types/lab'

// The effects an experiment may use by name (fx.sky, fx.water, fx.particles, …), handed to the frame only when its code names one (services/lab/frameLibrary.ts).
// They read three.js from the scene's own library, which runs first. What a model would write in 300 lines, and mostly badly, is one call.

const FINISH = `
  #include <tonemapping_fragment>
  #include <colorspace_fragment>`

const SKY_VERTEX = `
varying vec3 way;
void main() { way = position; vec4 at = projectionMatrix * vec4(mat3(viewMatrix) * position, 1.0); gl_Position = at.xyww; }`
const SKY_FRAGMENT = `
uniform sampler2D grain; uniform vec3 top; uniform vec3 horizon; uniform vec3 sun; uniform vec3 sunColor; uniform float clouds; uniform float stars; uniform float time;
varying vec3 way;
float speck(vec3 p) { p = fract(p * vec3(0.1031, 0.1030, 0.0973)); p += dot(p, p.yxz + 33.33); return fract((p.x + p.y) * p.z); }
void main() {
  vec3 d = normalize(way);
  float up = max(d.y, 0.0);
  vec3 colour = mix(horizon, top, pow(up, 0.5));
  if (d.y < 0.0) colour = mix(horizon, horizon * 0.35, min(1.0, -d.y * 4.0));
  float near = max(0.0, dot(d, sun));
  colour += sunColor * (pow(near, 1200.0) * 5.0 + pow(near, 60.0) * 0.28 + pow(near, 6.0) * 0.12);
  if (stars > 0.0) { vec3 s = d * 260.0; float k = speck(floor(s)); float c = length(fract(s) - 0.5); colour += step(1.0 - 0.006 * stars, k) * smoothstep(0.45, 0.0, c) * (0.4 + 2.0 * fract(k * 991.0)); }
  if (clouds > 0.0 && d.y > 0.015) {
    vec2 p = d.xz / (d.y + 0.12) * 0.09;
    vec4 a = texture2D(grain, p + time * 0.0012);
    vec4 b = texture2D(grain, p * 2.7 - time * 0.0016);
    float full = smoothstep(1.02 - clouds * 0.75, 1.32 - clouds * 0.6, a.r * 1.05 + b.g * 0.42);
    float lit = 0.62 + 0.5 * clamp(dot(normalize(vec3(a.b - 0.5, 0.35, a.a - 0.5)), sun), 0.0, 1.0);
    colour = mix(colour, mix(horizon, vec3(1.0), 0.45) * lit * (0.45 + sunColor * 0.65), full * smoothstep(0.015, 0.16, d.y) * 0.92);
  }
  gl_FragColor = vec4(colour, 1.0);${FINISH}
}`

interface Air { top: Color; horizon: Color; sun: Vector3; sunColor: Color }
const airs = new WeakMap<Scene, Air>()

function sky(stage: LabStage, options: LabSkyOptions = {}) {
  const { clouds = 0.4, stars = 0 } = options
  const air: Air = {
    top: new Color(options.top ?? '#2a68b8'), horizon: new Color(options.horizon ?? '#bcd6e8'),
    sun: new Vector3(...(options.sun ?? [0.5, 0.6, -0.4])).normalize(), sunColor: new Color(options.sunColor ?? '#fff2d8'),
  }
  airs.set(stage.scene, air)
  if (stage.sun) {
    stage.sun.userData.from = air.sun
    stage.sun.color.copy(air.sunColor)
  }
  const material = new ShaderMaterial({
    vertexShader: SKY_VERTEX, fragmentShader: SKY_FRAGMENT, side: BackSide, depthWrite: false,
    uniforms: { grain: { value: noisePicture() }, top: { value: air.top }, horizon: { value: air.horizon }, sun: { value: air.sun }, sunColor: { value: air.sunColor }, clouds: { value: clouds }, stars: { value: stars }, time: { value: 0 } },
  })
  const mesh = new Mesh(new SphereGeometry(1, 32, 20), material)
  mesh.frustumCulled = false
  mesh.renderOrder = -1
  mesh.userData.backdrop = true
  stage.scene.add(mesh)
  if (clouds > 0) stage.onFrame((_dt, time) => { material.uniforms.time!.value = time })
  return { mesh, uniforms: material.uniforms }
}

const WATER_VERTEX = `
attribute float foam; attribute float deepness; varying vec3 place; varying vec3 facing; varying float vFoam; varying float vDeep;
void main() { vFoam = foam; vDeep = deepness; facing = normalize(mat3(modelMatrix) * normal); vec4 w = modelMatrix * vec4(position, 1.0); place = w.xyz; gl_Position = projectionMatrix * viewMatrix * w; }`
const WATER_FRAGMENT = `
uniform sampler2D grain; uniform vec3 deep; uniform vec3 shallow; uniform vec3 top; uniform vec3 horizon; uniform vec3 sun; uniform vec3 sunColor; uniform float time; uniform float unit; uniform float fathom; uniform float film; uniform float ripples;
varying vec3 place; varying vec3 facing; varying float vFoam; varying float vDeep;
void main() {
  if (vDeep < ${DRY.toFixed(3)}) discard;
  vec3 view = cameraPosition - place; float far = length(view); view /= far;
  vec2 p = place.xz / unit;
  vec2 slope = (texture2D(grain, p * 1.7 + time * vec2(0.012, 0.008)).ba - 0.5) + (texture2D(grain, p * 5.3 - time * vec2(0.016, 0.021)).ba - 0.5) * 0.7;
  slope *= ripples * 0.55 / (1.0 + far / unit * 0.7);
  vec3 n = normalize(facing + vec3(slope.x, 0.0, slope.y));
  float fresnel = 0.02 + 0.98 * pow(1.0 - max(dot(n, view), 0.0), 5.0);
  vec3 r = reflect(-view, n); r.y = abs(r.y);
  vec3 mirror = mix(horizon, top, pow(r.y, 0.5));
  float thick = 1.0 - exp(-vDeep / fathom * 4.0);
  float through = pow(max(0.0, dot(view, -sun) * 0.5 + 0.5), 3.0) * smoothstep(0.1, 0.8, 1.0 - n.y) + max(0.0, 1.0 - n.y) * 0.6;
  vec3 body = mix(shallow, deep, thick) * (0.35 + 0.65 * max(dot(n, sun), 0.0)) + shallow * through * 0.7;
  vec3 colour = mix(body, mirror, fresnel * 0.85);
  colour += sunColor * pow(max(dot(r, sun), 0.0), 220.0) * 1.1;
  float lace = texture2D(grain, p * 7.0 + time * 0.01).g * 0.6 + texture2D(grain, p * 19.0 - time * 0.02).r * 0.5;
  // Foam is torn, not a sheet: thin threads where there is little, thick clots with holes where there is most.
  float torn = (lace - 0.55) * 1.7 + 0.5;
  float white = smoothstep(1.0 - vFoam, 1.7 - vFoam, torn + vFoam * 0.25);
  colour = mix(colour, mix(vec3(1.0), sunColor, 0.4) * (0.35 + 0.35 * torn + 0.4 * max(dot(n, sun), 0.0)), white * step(0.01, vFoam));
  colour = mix(colour, horizon, smoothstep(unit * 2.0, unit * 9.0, far) * 0.92);
  gl_FragColor = vec4(colour, max(white * step(0.01, vFoam), mix(0.45, 1.0, smoothstep(0.0, 0.9, thick))) * smoothstep(0.0, film, vDeep));${FINISH}
}`

const WATER_CELLS = 128
const MOST_CELLS = 200
/** How far the still sea goes on round the square that moves, in its own sizes. */
const SEA = 12
/** Foam: what makes it, and how much of it is left after a second. */
const STEEP = 0.28
const FAST = 4
const FOAM_KEPT = 0.45
/** Even a breaking wave shows water through its foam. */
const MOST_FOAM = 0.7

/** The sea, a lake or a flood: a square of moving water with a still sea round it to the horizon. */
function water(stage: LabStage, options: LabWaterOptions = {}) {
  const { size = 40, level = 0, ripples = 1, height, ground } = options
  const n = Math.max(16, Math.min(MOST_CELLS, Math.round(options.cells ?? WATER_CELLS)))
  const flow = ground ? shallowWater(size, n, level, ground) : null
  // The depth of the open sea here: what lies deeper than most of it looks as deep.
  const fathom = flow ? flow.depth.reduce((most, d) => Math.max(most, d), DRY) : size
  const air = airs.get(stage.scene)
  const haze = new Color(options.sky ?? air?.horizon ?? '#bcd6e8')
  const material = new ShaderMaterial({
    vertexShader: WATER_VERTEX, fragmentShader: WATER_FRAGMENT, transparent: true, side: DoubleSide,
    // A floor drawn at the very level of the sea lies under it.
    polygonOffset: true, polygonOffsetFactor: -1, polygonOffsetUnits: -4,
    uniforms: {
      grain: { value: noisePicture() }, deep: { value: new Color(options.deep ?? '#06304a') }, shallow: { value: new Color(options.shallow ?? '#2fa39c') }, top: { value: air?.top ?? haze }, horizon: { value: haze },
      sun: { value: air?.sun ?? new Vector3(0.5, 0.6, 0.4).normalize() }, sunColor: { value: air?.sunColor ?? new Color('#ffffff') }, time: { value: 0 }, unit: { value: size / 2 }, fathom: { value: fathom }, film: { value: flow?.film ?? DRY }, ripples: { value: ripples },
    },
  })
  const geometry = new PlaneGeometry(size, size, n - 1, n - 1).rotateX(-Math.PI / 2)
  const at = geometry.attributes.position as BufferAttribute
  const normal = geometry.attributes.normal as BufferAttribute
  const foam = new BufferAttribute(new Float32Array(n * n), 1)
  const deepness = new BufferAttribute(new Float32Array(n * n).fill(fathom), 1)
  geometry.setAttribute('foam', foam)
  geometry.setAttribute('deepness', deepness)
  const mesh = new Mesh(geometry, material)
  mesh.frustumCulled = false
  mesh.renderOrder = 1

  const outer = new Shape().moveTo(-SEA * size, -SEA * size).lineTo(SEA * size, -SEA * size).lineTo(SEA * size, SEA * size).lineTo(-SEA * size, SEA * size)
  const e = size / 2
  outer.holes.push(new Shape().moveTo(-e, -e).lineTo(-e, e).lineTo(e, e).lineTo(e, -e))
  const rim = new ShapeGeometry(outer).rotateX(-Math.PI / 2)
  const corners = rim.attributes.position!.count
  rim.setAttribute('foam', new BufferAttribute(new Float32Array(corners), 1))
  rim.setAttribute('deepness', new BufferAttribute(new Float32Array(corners).fill(fathom), 1))
  const sea = new Mesh(rim, material)
  sea.position.y = level
  sea.userData.backdrop = true
  stage.scene.add(mesh, sea)

  const tops = new Float32Array(n * n)
  const cell = size / (n - 1)
  // A dry cell beside water carries that water's level on under the land, so the land itself cuts the edge of the water and not the grid.
  const runAshore = (depth: Float32Array) => {
    for (let i = 0; i < tops.length; i++) {
      if (depth[i]! > DRY) continue
      const x = i % n
      let sum = 0
      let wet = 0
      if (x > 0 && depth[i - 1]! > DRY) { sum += tops[i - 1]!; wet++ }
      if (x < n - 1 && depth[i + 1]! > DRY) { sum += tops[i + 1]!; wet++ }
      if (i >= n && depth[i - n]! > DRY) { sum += tops[i - n]!; wet++ }
      if (i < n * (n - 1) && depth[i + n]! > DRY) { sum += tops[i + n]!; wet++ }
      if (!wet) continue
      tops[i] = Math.min(tops[i]!, sum / wet)
      deepness.setX(i, 2 * DRY)
    }
  }
  let now = 0
  let drawn = false
  const update = (dt: number, time: number) => {
    now = time
    material.uniforms.time!.value = time
    // Still water moves only in its shader.
    if (drawn && !flow && !height) return
    drawn = true
    flow?.advance(dt)
    for (let i = 0; i < tops.length; i++) {
      if (flow) {
        const top = flow.land[i]! + flow.depth[i]!
        tops[i] = flow.land[i]! < level ? level + (top - level) * flow.shown(i) : top
        // At its edge the square looks as deep as the still sea it meets, or the line between them shows.
        const own = flow.land[i]! < level ? flow.shown(i) : 1
        deepness.setX(i, flow.depth[i]! * own + fathom * (1 - own))
      } else tops[i] = level + (height ? height(at.getX(i), at.getZ(i), time) : 0)
    }
    if (flow) runAshore(flow.depth)
    const kept = FOAM_KEPT ** dt
    for (let i = 0; i < tops.length; i++) {
      const x = i % n
      // Beside dry land the water is level with itself, not with the hill.
      const top = tops[i]!
      const beside = (inside: boolean, j: number) => (inside && (!flow || flow.depth[j]! > DRY) ? tops[j]! : top)
      const dx = (beside(x < n - 1, i + 1) - beside(x > 0, i - 1)) / (2 * cell)
      const dz = (beside(i < n * (n - 1), i + n) - beside(i >= n, i - n)) / (2 * cell)
      const long = 1 / Math.hypot(dx, 1, dz)
      at.setY(i, top)
      normal.setXYZ(i, -dx * long, long, -dz * long)
      const steep = Math.hypot(dx, dz)
      const made = Math.max((steep - STEEP) / STEEP, flow ? (flow.speedAt(i) - FAST) / FAST : 0)
      // A film running off a hill is as steep as the hill, and is no breaking wave.
      const body = flow ? Math.min(1, flow.depth[i]! / (3 * flow.film)) : 1
      foam.setX(i, Math.min(MOST_FOAM * body, Math.max(foam.getX(i) * kept, made)))
    }
    for (const a of [at, normal, foam, deepness]) a.needsUpdate = true
  }
  update(0, 0)
  stage.onFrame(update)
  return {
    mesh, uniforms: material.uniforms,
    /** The height of the surface at a place, for what floats. */
    heightAt(x: number, z: number) {
      const c = (v: number) => Math.max(0, Math.min(n - 1, Math.round((v + e) / cell)))
      return tops[c(z) * n + c(x)]!
    },
    depthAt: (x: number, z: number) => (flow ? flow.depth[flow.indexOf(x, z)]! : size),
    push: (x: number, z: number, radius: number, amount: number) => flow?.push(x, z, radius, amount),
    wave: (side: LabWaterSide, tall: number, width?: number) => flow?.wave(side, tall, width),
    /** Drawn at once, since a paused stage does not call for the next step. */
    reset() { flow?.reset(); foam.array.fill(0); update(0, now) },
  }
}

const glow = (gl: WebGLRenderer, scene: Scene, camera: PerspectiveCamera, width: number, height: number) => makeRig(gl, scene, camera, { bloom: true, occlusion: false }, width, height)

Object.assign(globalThis, { fx: { sky, water, particles, texture, noise, glow, surface, box, fit } })
