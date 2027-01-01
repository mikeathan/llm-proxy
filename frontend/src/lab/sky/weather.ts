import { drainage } from './hollows'
import { LinearFilter, DataTexture, BufferAttribute, BufferGeometry, Color, DepthTexture, LineSegments, type Material, Mesh, MeshStandardMaterial, type Object3D, OrthographicCamera, Points, ShaderMaterial, UnsignedIntType, Vector2, Vector3, Vector4, WebGLRenderTarget } from 'three'
import { fieldOf } from '../field/field'
import { shareOfDay } from './daylight'
import { lightning } from './lightning'
import { ruinsOf } from '../events/ruin'
import { isSmall } from '../small'
import { vec } from '../vec'
import type { LabSceneShares, LabStage, LabWeatherOptions } from '../../types/lab'
import type { LabPoint } from '../../types/lab/physics'

// Rain, snow, dust and wind for any scene of the Lab (ADR-0193): fx.weather(stage, options). It falls round what is looked at, in shaders alone. A picture of the
// scene from above, taken a few times a second, says what lies under a roof: there nothing falls, nothing gets wet and no snow lies.

const DROPS = 9000
/** Fewer on a phone, which draws each of them over the whole picture again. */
const FLAKES = { full: 15000, few: 9000 }
const GRAINS = 2600
/** How wide the falling square is, for how far off the camera stands, and in what steps it follows: else every zoom would make all of it swim. */
const WIDE = 1.5
const STEPS = 1.4
/** A fall right through it takes so long, in seconds. Seen from far off real drops would hang in the air. */
const FALLS = { rain: 0.9, snow: 7, dust: 3 }
/** Speeds in metres a second, by which wind slants them. */
const REAL = { rain: 9, snow: 1.5 }
const PICTURE = 512
/** How far outward of a wall it is asked what hangs over it, as a share of the width of the picture from above: two of its points. */
const WALL_REACH = (2 / PICTURE).toFixed(6)
const LOOKS_EVERY = 0.25
/** Snow that falls as hard as it can has covered all in so many seconds, and the lightest snow in a few times that; rain wets, and washes snow off, sooner. */
const COVERS = 10
const THINNEST = 0.4
/** Rain or snow this hard falls from a closed sky, which hides so much of the blue; it draws over in so many seconds. */
const [CLOSED, CLOUDED, CLOUDS_S] = [0.5, 0.92, 6]
/** What lies, and how wet it is, where it already snows or rains as the scene begins. */
const [BEGUN, BEGUN_WET] = [0.35, 0.6]
const WETS = 6
const MELTS = 10
const DRIES = 40
const CALM_DUST = 4
/** How thick a cloud of dust is where it blows as hard as it can. */
const DUSTY = 0.09
/** The widest a flake or a cloud of dust is drawn, as a share of the picture's height. */
const MOST_SHARE = { snow: 0.018, dust: 0.16 }

const PLACE = `
uniform float time; uniform float wide; uniform vec3 middle; uniform vec3 going; uniform sampler2D above; uniform vec4 seen; uniform float amount; uniform float ground;
attribute vec4 seed;
vec3 placed(vec3 s) { return middle + (fract(s + (going * time - middle) / wide) - 0.5) * wide; }
float roofAt(vec2 p) { vec2 uv = vec2((p.x - seen.x) / seen.z + 0.5, 0.5 - (p.y - seen.y) / seen.z); if (uv.x < 0.0 || uv.y < 0.0 || uv.x > 1.0 || uv.y > 1.0) return -1e9; float d = texture2D(above, uv).r; return d >= 0.9999 ? -1e9 : seen.w * (0.5 - d); }
float hidden(vec3 p) { return seed.w > amount || p.y < roofAt(p.xz) + ground ? 1.0 : 0.0; }`
const LINE_VERTEX = `${PLACE}
attribute float end; varying float vEnd;
void main() { vEnd = end; vec3 p = placed(seed.xyz); vec3 tail = p - normalize(going) * wide * 0.022 * end;
  gl_Position = hidden(p) > 0.5 ? vec4(2.0, 2.0, 2.0, 1.0) : projectionMatrix * viewMatrix * vec4(tail, 1.0); }`
const LINE_FRAGMENT = `
uniform vec3 tint; uniform float day; varying float vEnd;
void main() { gl_FragColor = vec4(tint * day, 0.42 * (1.0 - vEnd));
  #include <colorspace_fragment>
}`
const DOT_VERTEX = `${PLACE}
uniform float tall; uniform float size; uniform float most; uniform float sways; varying float vSeed; varying float vNear;
void main() { vSeed = seed.w / max(0.01, amount); vec3 p = placed(seed.xyz);
  p.xz += sin(time * (0.6 + seed.xy) + seed.zx * 40.0) * wide * sways;
  vec4 at = viewMatrix * vec4(p, 1.0); gl_Position = hidden(p) > 0.5 ? vec4(2.0, 2.0, 2.0, 1.0) : projectionMatrix * at;
  // What is right before the eye is a great soft disc, not a flake: it is held to a share of the picture's height, and fades as it comes near.
  vNear = smoothstep(0.03 * wide, 0.16 * wide, -at.z);
  gl_PointSize = clamp(tall * wide * size * (0.6 + 0.8 * seed.x) * projectionMatrix[1][1] / max(0.01, -at.z), 1.0, max(1.0, tall * most)); }`
const DOT_FRAGMENT = `
uniform vec3 tint; uniform float day; uniform float dense; varying float vSeed; varying float vNear;
void main() { float r = length(gl_PointCoord * 2.0 - 1.0); if (r > 1.0) discard; gl_FragColor = vec4(tint * day, dense * vNear * smoothstep(1.0, 0.2, r));
  #include <colorspace_fragment>
}`

const LAID_VERTEX = `#include <project_vertex>
{ vec4 weatherAt = vec4(transformed, 1.0);
#ifdef USE_INSTANCING
  weatherAt = instanceMatrix * weatherAt;
#endif
  vWeather = (modelMatrix * weatherAt).xyz; }`
/** So many places that heat has cleared of snow are kept, and each is so wide where nothing says, in metres. */
const [SPOTS, HOT] = [8, 6]
/** The points of a side of the picture of a land's hollows and streams, and how deep, in metres, is as deep as it tells. */
const [HOLLOWS, DEEPEST] = [256, 0.4]
/** A stream shows where so much land drains through a place, in square metres, and never where fewer cells than this do; it is at its fullest at so many times
 * that. One is as wide as a cell of the picture: where that is many metres it would be a road drawn over the hills, and it shows the fainter. */
const [CATCHMENT, STREAM, FULL, NARROW] = [6000, 60, 40, 2.5]
/** What faces the sky and has nothing over it is covered with snow, or shines with water. */
const LAID_COLOUR = `{ vec3 face = normalize(cross(dFdx(vWeather), dFdy(vWeather)));
  // A wall asks just outward of itself: right over it is the edge of its own roof, which the picture from above hits and misses by turns, in bands.
  vec2 beside = vWeather.xz + face.xz * weatherSeen.z * ${WALL_REACH};
  vec2 uvW = vec2((beside.x - weatherSeen.x) / weatherSeen.z + 0.5, 0.5 - (beside.y - weatherSeen.y) / weatherSeen.z);
  float roof = -1e9;
  if (uvW.x > 0.0 && uvW.y > 0.0 && uvW.x < 1.0 && uvW.y < 1.0) roof = weatherSeen.w * (0.5 - texture2D(weatherAbove, uvW).r) + weatherMiddle;
  float open = 1.0 - smoothstep(0.004, 0.02, (roof - vWeather.y) / weatherSeen.z);
  // Which way a face looks is not told by its corners: seen from above it is its upper side.
  float up = abs(face.y) * step(0.0, (cameraPosition.y - vWeather.y) + weatherSeen.z);
  // How level it lies is asked of its smooth shape: by its triangles, each with a slope of its own, a puddle ended in straight lines and a peak was snowed over in facets.
  float lies = up;
#ifndef FLAT_SHADED
  vec3 smoothly = inverseTransformDirection(normalize(vNormal), viewMatrix);
  // Leaves are lit as a round crown is, whichever way each of them faces: there the face itself is asked.
  lies = mix(up, min(1.0, abs(smoothly.y)) * step(0.001, up), smoothstep(0.75, 0.93, abs(dot(smoothly, face))));
#endif
  // Drifts: thicker in some places than in others, which fill in first and are lit from the side.
  vec2 patchW = vWeather.xz / (weatherMetre * 3.5);
  float drift = weatherNoise(patchW) * 0.65 + weatherNoise(patchW * 3.7) * 0.35;
  weatherSnow = smoothstep(0.18, 0.62, lies * open - (1.0 - weatherLaid.x) * (0.15 + 0.6 * (1.0 - drift))) * smoothstep(0.0, 0.3, weatherLaid.x);
  // Rain is driven against walls, under an overhang too: a dry strip the whole way down beneath one read as a fault.
  weatherWet = mix(0.85, open, up) * weatherLaid.y;
  // Snow melts near heat, and leaves the place wet.
  float melted = 0.0;
  for (int i = 0; i < ${SPOTS}; i++) if (weatherHeat[i].w > 0.0) melted = max(melted, 1.0 - smoothstep(0.7, 1.0, distance(vWeather.xz, weatherHeat[i].xy) / weatherHeat[i].w));
  weatherWet = max(weatherWet, melted * step(0.01, weatherSnow) * open);
  weatherSnow *= 1.0 - melted;
  // Water stands in the hollows of what is flat, and drops make rings in it.
  float level = smoothstep(0.975, 0.997, lies) * open * (1.0 - weatherSnow);
  weatherPool = smoothstep(0.6, 0.74, weatherNoise(vWeather.xz / (weatherMetre * 2.2) + 17.0)) * smoothstep(0.3, 1.0, weatherLaid.y) * level * (1.0 - smoothstep(0.1, 0.4, fwidth(vWeather.x / weatherMetre)));
  // Where the land has a hollow the rain has run into it, on a slope too that the noise would leave dry.
  // Only over the land's own square: beyond it the picture's edge would be drawn out into straight lines.
  vec2 uvR = vWeather.xz / max(1e-6, weatherHollowSize) + 0.5;
  float inside = step(abs(uvR.x - 0.5), 0.49) * step(abs(uvR.y - 0.5), 0.49);
  if (weatherHollowSize > 0.0) weatherPool = max(weatherPool, inside * smoothstep(0.15, 0.7, texture2D(weatherHollow, uvR).r) * smoothstep(0.4, 1.0, weatherLaid.y) * open * (1.0 - weatherSnow) * smoothstep(0.93, 0.99, lies));
  // Off what slopes it runs, gathered into streams down the land's folds: bright threads that move the way it goes.
  float stream = 0.0, glint = 0.0;
  if (weatherHollowSize > 0.0 && weatherRain > 0.0) {
    vec4 run = texture2D(weatherHollow, uvR);
    stream = inside * smoothstep(0.1, 0.85, run.g) * smoothstep(0.0, 0.3, weatherRain) * smoothstep(0.2, 0.7, weatherLaid.y) * open * (1.0 - weatherSnow) * smoothstep(0.35, 0.7, up);
    vec2 way = run.ba * 2.0 - 1.0;
    // Two pictures of the water that go the same way, each begun anew while the other is the one seen, or the turns of the way would tear it.
    float one = fract(weatherTime * 0.8), two = fract(weatherTime * 0.8 + 0.5);
    vec2 on = vWeather.xz / (weatherMetre * 1.3);
    float ripple = mix(weatherNoise(on - way * one * 2.4), weatherNoise(on - way * two * 2.4 + 37.0), abs(2.0 * one - 1.0));
    glint = smoothstep(0.6, 0.9, ripple) * stream * (1.0 - smoothstep(0.15, 0.5, fwidth(on.x)));
  }
  float ring = 0.0;
  if (weatherRain > 0.0 && level > 0.0) {
    vec2 drop = vWeather.xz / (weatherMetre * 0.7);
    vec2 cell = floor(drop);
    float chance = weatherHash(cell);
    float age = fract(weatherTime * (1.3 + chance) + chance * 7.0);
    float far = length(fract(drop) - 0.25 - 0.5 * vec2(weatherHash(cell + 3.1), weatherHash(cell + 8.7)));
    // Gone where a ring would be finer than a point of the picture, or the ground glitters.
    ring = (1.0 - smoothstep(0.0, 0.07, abs(far - age * 0.45))) * (1.0 - age) * weatherRain * level * (1.0 - smoothstep(0.08, 0.3, fwidth(drop.x)));
  }
  vec3 wetColour = diffuseColor.rgb * (1.0 - 0.45 * weatherWet) * (1.0 - 0.45 * weatherPool) * (1.0 - 0.25 * stream) + ring * 0.16 + glint * 0.08;
  diffuseColor.rgb = mix(wetColour, vec3(0.9, 0.93, 0.98) * (0.86 + 0.14 * drift), weatherSnow); }`

const LAID_HEAD = `varying vec3 vWeather; uniform vec2 weatherLaid; uniform sampler2D weatherAbove; uniform vec4 weatherSeen; uniform float weatherMiddle; uniform float weatherMetre; uniform float weatherTime; uniform float weatherRain; float weatherSnow = 0.0; float weatherWet = 0.0; float weatherPool = 0.0; uniform vec4 weatherHeat[${SPOTS}]; uniform sampler2D weatherHollow; uniform float weatherHollowSize;
float weatherHash(vec2 p) { return fract(sin(dot(p, vec2(12.9898, 78.233))) * 43758.5453); }
float weatherNoise(vec2 p) { vec2 i = floor(p), f = fract(p); f = f * f * (3.0 - 2.0 * f); return mix(mix(weatherHash(i), weatherHash(i + vec2(1.0, 0.0)), f.x), mix(weatherHash(i + vec2(0.0, 1.0)), weatherHash(i + vec2(1.0, 1.0)), f.x), f.y); }`

const share = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? Math.max(0, Math.min(1, v)) : 0)

export function weather(stage: LabStage, options: LabWeatherOptions = {}) {
  const { scene, renderer } = stage
  const shares = scene.userData as LabSceneShares
  const wind = (shares.wind ??= new Vector3())
  if (options.wind) vec(options.wind, wind)
  const first = { rain: share(options.rain), snow: share(options.snow), dust: share(options.dust), wind: wind.clone(), lightning: share(options.lightning) }
  const now = { rain: first.rain, snow: first.snow, dust: first.dust, lightning: first.lightning }
  const laid = new Vector2()

  // Two, by turns: what is drawn into one reads the other.
  let [target, spare] = [0, 1].map(() => new WebGLRenderTarget(PICTURE, PICTURE, { depthTexture: new DepthTexture(PICTURE, PICTURE, UnsignedIntType) })) as [WebGLRenderTarget, WebGLRenderTarget]
  const above = { value: spare.depthTexture }
  const eye = new OrthographicCamera()
  eye.up.set(0, 0, -1)
  /** The middle and the width of what the picture from above shows, and how far down it looks. */
  const seen = { x: 0, y: 0, z: 1, w: 1 }
  const middle = new Vector3()
  const seenMiddle = { value: 0 }
  /** `day` is how much light falls on what falls: unlit, dust hung before the eye by night as bright discs. */
  const shared = { time: { value: 0 }, wide: { value: 1 }, middle: { value: middle }, above, seen: { value: seen }, ground: seenMiddle, tall: { value: 1 }, day: { value: 1 } }

  const seeds = (n: number, ends = 1) => {
    const geometry = new BufferGeometry()
    const all = new Float32Array(n * ends * 4)
    for (let i = 0; i < n; i++) {
      const s = [Math.random(), Math.random(), Math.random(), Math.random()]
      for (let e = 0; e < ends; e++) all.set(s, (i * ends + e) * 4)
    }
    geometry.setAttribute('seed', new BufferAttribute(all, 4))
    geometry.setAttribute('position', new BufferAttribute(new Float32Array(n * ends * 3), 3))
    if (ends === 2) geometry.setAttribute('end', new BufferAttribute(new Float32Array(n * 2).map((_v, i) => i % 2), 1))
    return geometry
  }
  const made = (dots: boolean, tint: string, own: Record<string, { value: unknown }>) => new ShaderMaterial({
    vertexShader: dots ? DOT_VERTEX : LINE_VERTEX, fragmentShader: dots ? DOT_FRAGMENT : LINE_FRAGMENT, transparent: true, depthWrite: false,
    uniforms: { ...shared, going: { value: new Vector3(0, -1, 0) }, amount: { value: 0 }, tint: { value: new Color(tint) }, ...own },
  })
  const falls = {
    rain: new LineSegments(seeds(DROPS, 2), made(false, '#b8c8d8', {})),
    snow: new Points(seeds(isSmall() ? FLAKES.few : FLAKES.full), made(true, '#ffffff', { size: { value: 0.0055 }, most: { value: MOST_SHARE.snow }, sways: { value: 0.006 }, dense: { value: 0.9 } })),
    dust: new Points(seeds(GRAINS), made(true, '#b89468', { size: { value: 0.075 }, most: { value: MOST_SHARE.dust }, sways: { value: 0.02 }, dense: { value: DUSTY } })),
  }
  const kinds = ['rain', 'snow', 'dust'] as const
  for (const kind of kinds) {
    const o = falls[kind]
    o.frustumCulled = false
    o.renderOrder = 3
    o.userData = { backdrop: true, shadowed: true, weather: true }
    scene.add(o)
  }

  // Every solid surface of the scene can be snowed on. A material that the scene gets later is taken in when it is next looked at.
  const taken = new WeakSet<Material>()
  const [metre, falling] = [{ value: 1 }, { value: 0 }]
  const uniforms = { weatherLaid: { value: laid }, weatherAbove: above, weatherSeen: { value: seen }, weatherMiddle: seenMiddle, weatherMetre: metre, weatherTime: shared.time, weatherRain: falling, weatherHeat: { value: Array.from({ length: SPOTS }, () => new Vector4()) }, weatherHollow: { value: new DataTexture(new Uint8Array(HOLLOWS * HOLLOWS * 4), HOLLOWS, HOLLOWS) }, weatherHollowSize: { value: 0 } }
  function lay(material: Material) {
    if (taken.has(material) || !(material instanceof MeshStandardMaterial) || material.transparent) return
    taken.add(material)
    // Nothing but the weather is laid on it: it can still be drawn low (lowPoly.ts).
    if (!Object.prototype.hasOwnProperty.call(material, 'onBeforeCompile')) material.userData.weather = true
    const before = material.onBeforeCompile
    // three.js names a shader by the text of `onBeforeCompile` where a material has no name for it. That is taken now: asked after, it is the text below, the same for
    // all of them, and the roads of a land were drawn with the shader of a city's walls.
    const text = before.toString()
    const key = Object.prototype.hasOwnProperty.call(material, 'customProgramCacheKey') ? material.customProgramCacheKey.bind(material) : () => text
    material.onBeforeCompile = (shader, gl) => {
      before.call(material, shader, gl)
      Object.assign(shader.uniforms, uniforms)
      shader.vertexShader = shader.vertexShader.replace('void main() {', 'varying vec3 vWeather;\nvoid main() {').replace('#include <project_vertex>', LAID_VERTEX)
      // One that works out for itself how rough it is has no such line: without it neither snow nor rain was ever seen on it, and nothing said so.
      const line = ['#include <roughnessmap_fragment>', '#include <metalnessmap_fragment>', '#include <normal_fragment_begin>', '#include <lights_physical_fragment>'].find((l) => shader.fragmentShader.includes(l))
      if (line && line !== '#include <roughnessmap_fragment>') shader.fragmentShader = shader.fragmentShader.replace(line, `${LAID_COLOUR}\n${line}`)
      shader.fragmentShader = shader.fragmentShader
        .replace('void main() {', `${LAID_HEAD}\nvoid main() {`)
        // Not after the surface's own colour: what a material paints there itself (the ground, a street, a wall) comes after that and covered the snow.
        .replace('#include <roughnessmap_fragment>', `${LAID_COLOUR}\n#include <roughnessmap_fragment>\nroughnessFactor = mix(mix(mix(roughnessFactor, 0.4, weatherWet * 0.6), 0.16 + 0.2 * weatherRain, weatherPool), 0.95, weatherSnow);`)
        .replace('#include <metalnessmap_fragment>', '#include <metalnessmap_fragment>\nmetalnessFactor *= 1.0 - weatherSnow;')
    }
    material.customProgramCacheKey = () => `${key()}/weather`
    material.needsUpdate = true
  }

  /** Where the camera looks, and how much of it is in the picture. */
  function aim() {
    const away = Math.max(1e-3, stage.camera.position.distanceTo(stage.controls.target))
    const wide = STEPS ** Math.ceil(Math.log(away * WIDE) / Math.log(STEPS))
    shared.wide.value = wide
    // Half way to what is looked at: it falls before the eye as well as round the thing.
    middle.copy(stage.controls.target).lerp(stage.camera.position, 0.3)
  }
  function lookDown() {
    const wide = shared.wide.value * 1.5
    const { target: at } = stage.controls
    Object.assign(seen, { x: at.x, y: at.z, z: wide, w: wide * 4 })
    seenMiddle.value = at.y
    eye.left = eye.bottom = -wide / 2
    eye.right = eye.top = wide / 2
    eye.near = 0
    eye.far = seen.w
    eye.position.set(at.x, at.y + seen.w / 2, at.z)
    eye.lookAt(at.x, at.y, at.z)
    eye.updateProjectionMatrix()
    const hidden: Object3D[] = []
    scene.traverse((o) => {
      if (!o.visible) return
      const [material] = [(o as Mesh).material].flat() as (Material | undefined)[]
      if (!material) return
      for (const m of [(o as Mesh).material].flat()) lay(m)
      // Water, smoke, the sky and the like are no roof.
      if (material.transparent || !material.depthWrite) hidden.push(o)
    })
    for (const o of hidden) o.visible = false
    const [was, background, shadows, tone] = [renderer.getRenderTarget(), scene.background, renderer.shadowMap.autoUpdate, renderer.toneMapping]
    scene.background = null
    renderer.shadowMap.autoUpdate = false
    renderer.setRenderTarget(target)
    renderer.clear()
    renderer.render(scene, eye)
    renderer.setRenderTarget(was)
    renderer.shadowMap.autoUpdate = shadows
    renderer.toneMapping = tone
    scene.background = background
    for (const o of hidden) o.visible = true
    above.value = target.depthTexture
    ;[target, spare] = [spare, target]
  }

  /** Made when it is first asked for: its light costs every surface of the scene a little. */
  // What a bolt sets alight may be a house the page built.
  const thunder = () => { ruinsOf(stage); return lightning(stage) }
  let bolts = first.lightning ? thunder() : null
  const struck = () => (bolts ??= thunder())

  /** (x, z, -, radius) of each place heat has cleared; radius 0 is none. */
  const spots = uniforms.weatherHeat.value
  function melt(x: number, z: number, radius: number) {
    if (!(radius > 0) || !Number.isFinite(x + z)) return
    const held = spots.find((s) => s.w > 0 && Math.hypot(s.x - x, s.y - z) < s.w / 2)
    const free = spots.find((s) => !(s.w > 0))
    if (held) held.w = Math.max(held.w, radius)
    else if (free) free.set(x, z, 0, radius)
    else {
      // What melted stays melted: with no place left the nearest is widened to take both in. The shader thins it out over its last third.
      const near = spots.reduce((best, s) => (Math.hypot(s.x - x, s.y - z) - s.w < Math.hypot(best.x - x, best.y - z) - best.w ? s : best))
      const far = Math.hypot(near.x - x, near.y - z)
      const [from, to] = [near.w * 0.7, radius * 0.7]
      if (far + to <= from) return
      const wide = Math.max(from, to, (far + from + to) / 2)
      const share = far ? Math.max(0, Math.min(1, (wide - from) / far)) : 0
      near.set(near.x + (x - near.x) * share, near.y + (z - near.y) * share, 0, wide / 0.7)
    }
  }
  const field = fieldOf(stage)
  field.add({
    react: ({ x, z, heat }) => { if (heat) melt(x, z, heat) },
    ignite: (x, z) => melt(x, z, HOT * metre.value),
  })
  /** A fire that has run on from where it was lit is looked for across what is seen. */
  function fires() {
    const step = shared.wide.value / 4
    const { target: at } = stage.controls
    for (let i = -1; i <= 1; i++) for (let k = -1; k <= 1; k++) {
      const found = field.fire(at.x + i * step, at.z + k * step, step)
      if (found) melt(found.x, found.z, HOT * metre.value)
    }
  }
  /** The land's hollows and streams, worked out when it first rains and again when a crater has been dug. */
  let dug = -1
  function hollows() {
    const { land } = shares
    if (!land || land.dug === dug) return
    dug = land.dug
    const texture = uniforms.weatherHollow.value
    const data = texture.image.data as Uint8Array
    const at = (k: number) => (k / (HOLLOWS - 1) - 0.5) * land.size
    const { deep, flow, ways } = drainage(HOLLOWS, Float32Array.from({ length: HOLLOWS * HOLLOWS }, (_v, i) => land.heightAt(at(i % HOLLOWS), at(Math.floor(i / HOLLOWS)))))
    const cell = land.size / (HOLLOWS - 1) / land.metre
    const [from, fine] = [Math.max(STREAM, CATCHMENT / (cell * cell)), Math.min(1, NARROW / cell)]
    for (let i = 0; i < deep.length; i++) {
      const past = flow[i]! / from
      const stream = past > 1 ? fine * Math.min(1, 0.3 + (0.7 * Math.log(past)) / Math.log(FULL)) : 0
      // A hollow many metres wide is not filled by a shower: shown in full, white sheets of water lay on the mountains.
      data.set([Math.min(255, (deep[i]! / (DEEPEST * land.metre)) * 255) * fine, stream * 255, 128 + ways[2 * i]! * 127, 128 + ways[2 * i + 1]! * 127], 4 * i)
    }
    texture.magFilter = texture.minFilter = LinearFilter
    texture.needsUpdate = true
    uniforms.weatherHollowSize.value = land.size
  }
  const begin = () => {
    for (const s of spots) s.set(0, 0, 0, 0)
    laid.set(first.snow ? BEGUN : 0, first.rain ? BEGUN_WET : 0)
  }
  begin()
  const buffered = new Vector2()
  let since = Infinity
  /** The first look is taken whatever the weather: it makes every surface ready, which would hold up the picture in which it begins to rain. */
  let looked = false
  let time = 0
  /** How far each kind has gone, so that a change of the wind bends its way and does not throw it. */
  function fall(kind: (typeof kinds)[number], amount: number) {
    const o = falls[kind]
    o.visible = amount > 0
    const { amount: many, going } = (o.material as ShaderMaterial).uniforms as { amount: { value: number }; going: { value: Vector3 } }
    // A little dust is a thin veil and not a few thick clouds of it, which hung before the eye as single discs: both how many there are and how thick each is go by its root.
    many.value = kind === 'dust' ? Math.sqrt(amount) : amount
    if (kind === 'dust') (o.material as ShaderMaterial).uniforms.dense!.value = DUSTY * Math.sqrt(amount)
    const { wide } = shared
    if (kind === 'dust') {
      const fast = Math.hypot(wind.x, wind.z)
      const k = wide.value / FALLS.dust / Math.max(CALM_DUST, fast)
      going.value.set((fast ? wind.x : CALM_DUST) * k, -0.02 * wide.value, wind.z * k)
    } else going.value.set(wind.x / REAL[kind], -1, wind.z / REAL[kind]).multiplyScalar(wide.value / FALLS[kind])
  }
  /** The sky over which cloud has been drawn already: another one, or one that begins anew, has it at once. */
  let covered: LabSceneShares['sky'] = undefined
  function cloudOver(dt: number) {
    const { sky } = shares
    if (!sky) return
    const falls = Math.min(1, Math.max(now.rain, now.snow) / CLOSED)
    sky.overcast(CLOUDED * falls * (2 - falls), dt, covered === sky ? CLOUDS_S : 0)
    covered = sky
  }
  function step(dt: number) {
    time += dt
    shared.time.value = time
    shared.day.value = shareOfDay(stage.sun)
    shared.tall.value = renderer.getDrawingBufferSize(buffered).y
    shares.rain = now.rain
    falling.value = now.rain
    metre.value = shares.metre ?? shares.land?.metre ?? 1
    shares.murk = Math.max(now.rain, now.snow, now.dust)
    bolts?.step(dt, now.lightning)
    cloudOver(dt)
    laid.x = Math.max(0, Math.min(1, laid.x + ((now.snow ? THINNEST + (1 - THINNEST) * now.snow : 0) / COVERS - now.rain / MELTS) * dt))
    laid.y = Math.max(0, Math.min(1, laid.y + (now.rain > 0 ? now.rain / WETS : -1 / DRIES) * dt))
    aim()
    for (const kind of kinds) fall(kind, now[kind])
    since += dt
    if (looked && (since < LOOKS_EVERY || !(now.rain || now.snow || now.dust || laid.lengthSq()))) return
    looked = true
    since = 0
    if (laid.x > 0) fires()
    if (now.rain > 0) hollows()
    lookDown()
  }
  stage.onFrame(step)
  const reset = () => {
    Object.assign(now, { rain: first.rain, snow: first.snow, dust: first.dust, lightning: first.lightning })
    bolts?.reset()
    covered = undefined
    wind.copy(first.wind)
    begin()
    time = 0
    since = Infinity
    dug = -1
    uniforms.weatherHollowSize.value = 0
  }
  return {
    /** How hard it falls, 0 to 1, now and to be set. */
    get rain() { return now.rain }, set rain(v: number) { now.rain = share(v) },
    get snow() { return now.snow }, set snow(v: number) { now.snow = share(v) },
    get dust() { return now.dust }, set dust(v: number) { now.dust = share(v) },
    /** How often lightning strikes by itself, 0 to 1. */
    get lightning() { return now.lightning }, set lightning(v: number) { now.lightning = share(v); if (now.lightning) struck() },
    /** One bolt now, at a place or where it finds something high; says where it struck. */
    strike(at?: LabPoint) { return struck().strike(at) },
    /** Metres a second. */
    get wind() { return wind }, set wind(v: LabPoint) { vec(v, wind) },
    /** How much snow lies and how wet it is, 0 to 1. */
    get lies() { return laid.x }, set lies(v: number) { laid.x = share(v) },
    get wet() { return laid.y }, set wet(v: number) { laid.y = share(v) },
    reset,
  }
}
