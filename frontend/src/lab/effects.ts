import { BackSide, BufferAttribute, Color, DoubleSide, Mesh, type PerspectiveCamera, PlaneGeometry, type Scene, ShaderMaterial, SphereGeometry, Vector3, Vector4, type WebGLRenderer, SRGBColorSpace } from 'three'
import { airless } from './field/air'
import { makeRig } from '../utils/canvas/sceneEffects'
import { noise, noisePicture, texture } from './looks/noise'
import { beam } from './sky/beam'
import { floatsOn } from './water/float'
import { FAR_OFF, isSea, looksOf, offShore, toned } from './water/looks'
import { frontSpray } from './water/frontSpray'
import { churn } from './water/bore'
import { squaresOf, turnsOf } from './water/flow/turns'
import { wreckageOn } from './water/wreckage'
import { CALMS, calmAt, MOST_WAVES, SHARP, WAVES_GLSL, waveAt, wavesOf } from './water/waves'
import { burst } from './burst/burst'
import { BOMBS, strike } from './events/strike'
import { liquid } from './liquid/liquid'
import { particles } from './looks/particles'
import { MOST_RINGS, splashesOn } from './water/splash'
import { isSmall } from './small'
import { between, carriedBy, feltIn, FOAM_KEPT, MOST_FOAM, seaRound, STEEP, offCliffs, onLand, runAshore } from './water/surf'
import { changingSky } from './sky/skyChange'
import { lightBySky } from './sky/skyLight'
import { box, fit, surface } from './looks/surfaces'
import { shade } from './stage/shade'
import { vec } from './vec'
import { seenBy } from './stage/tones'
import { ruinsOf } from './events/ruin'
import { coverOf } from './water/cover'
import { standingIn } from './water/standing'
import { washOf } from './water/washaway'
import { DRY, filmOf, shallowWater } from './water/water'
import { weather } from './sky/weather'
import type { LabAir, LabSceneShares, LabSkyOptions, LabStage, LabWaterOptions, LabWaterSide } from '../types/lab'

// The effects an experiment may use by name (fx.sky, fx.water, fx.particles, …), handed to the frame only when its code names one (services/lab/frameLibrary.ts).
// They read three.js from the scene's own library, which runs first. What a model would write in 300 lines, and mostly badly, is one call.

const FINISH = `
  #include <tonemapping_fragment>
  #include <colorspace_fragment>`

const SKY_VERTEX = `
varying vec3 way;
void main() { way = position; vec4 at = projectionMatrix * vec4(mat3(viewMatrix) * position, 1.0); gl_Position = at.xyww; }`
const SKY_FRAGMENT = `
uniform sampler2D grain; uniform vec3 top; uniform vec3 horizon; uniform vec3 sun; uniform vec3 sunColor; uniform float clouds; uniform float stars; uniform float time; uniform float disc; uniform vec3 ground; uniform float flash; uniform vec3 flashFrom; uniform float below;
varying vec3 way;
// How thick the cloud is over a place of its sheet: great heaps, broken into smaller ones, with a ragged edge.
float cloudAt(vec2 p) {
  return texture2D(grain, p + time * 0.0012).r * 1.05 + texture2D(grain, p * 2.7 - time * 0.0016).g * 0.42 + (texture2D(grain, p * 7.9 + time * 0.0009 + 0.37).r - 0.5) * 0.26;
}
float speck(vec3 p) { p = fract(p * vec3(0.1031, 0.1030, 0.0973)); p += dot(p, p.yxz + 33.33); return fract((p.x + p.y) * p.z); }
void main() {
  vec3 d = normalize(way);
  float up = max(d.y, 0.0);
  vec3 colour = mix(horizon, top, pow(up, 0.5));
  if (d.y < 0.0) colour = mix(horizon, horizon * (1.0 - 0.65 * below), min(1.0, -d.y * 4.0));
  float near = max(0.0, dot(d, sun));
  colour += sunColor * (disc * pow(near, 1200.0) * 5.0 + pow(near, 60.0) * 0.28 + pow(near, 6.0) * 0.12);
  if (stars > 0.0) { vec3 s = d * 260.0; float k = speck(floor(s)); float c = length(fract(s) - 0.5); colour += step(1.0 - 0.006 * stars, k) * smoothstep(0.45, 0.0, c) * (0.4 + 2.0 * fract(k * 991.0)); }
  if (clouds > 0.0 && d.y > 0.015) {
    vec2 p = d.xz / (d.y + 0.12) * 0.09;
    float thick = cloudAt(p), from = 1.02 - clouds * 0.75;
    float full = smoothstep(from, from + 0.24 + clouds * 0.1, thick);
    if (full > 0.0) {
      // Towards the sun there is less cloud on its lit side and more on its far one; its heart is dull, its thin rim bright.
      float toward = cloudAt(p + normalize(sun.xz + vec2(1e-4)) * 0.014);
      float lit = clamp(0.72 - (toward - thick) * 3.2, 0.0, 1.0);
      float deep = smoothstep(from + 0.12, from + 0.55, thick);
      vec3 bright = mix(horizon, vec3(1.0), 0.55) * (0.5 + sunColor * 0.68);
      vec3 dull = mix(horizon, top, 0.35) * 0.82;
      vec3 puff = mix(dull, bright, lit * (1.0 - 0.55 * deep));
      puff += sunColor * pow(near, 8.0) * (1.0 - deep) * 0.35;
      colour = mix(colour, puff, full * smoothstep(0.015, 0.16, d.y) * 0.94);
    }
    // Lightning lights the clouds from inside, most round where it strikes.
    colour += vec3(0.72, 0.78, 1.0) * flash * full * smoothstep(0.015, 0.16, d.y) * (0.06 + 0.7 * pow(max(0.0, dot(d, flashFrom)), 9.0)) * (0.4 + 0.5 * thick);
  }
  colour += vec3(0.5, 0.56, 0.8) * flash * 0.05;
  // As a light it is paler than it looks, and the ground throws some of it back (skyLight.ts).
  if (disc < 0.5) { colour = mix(vec3(dot(colour, vec3(0.3, 0.5, 0.2))), colour, 0.3); if (d.y < 0.0) colour = mix(colour, max(ground, vec3(dot(horizon, vec3(0.33))) * vec3(0.62, 0.56, 0.46)), min(1.0, -d.y * 5.0)); }
  gl_FragColor = vec4(colour, 1.0);${FINISH}
}`

const airs = new WeakMap<Scene, LabAir>()

/** How light the horizon of a day is, as HSL has it: the sky a stage starts with. */
const DAY = 0.82
function sky(stage: LabStage, options: LabSkyOptions = {}) {
  const { clouds = 0.4, stars = 0 } = options
  const air: LabAir = {
    top: new Color(options.top ?? '#2a68b8'), horizon: new Color(options.horizon ?? '#bcd6e8'),
    sun: vec(options.sun ?? [0.5, 0.6, -0.4]).normalize(), sunColor: new Color(options.sunColor ?? '#fff2d8'),
  }
  airs.set(stage.scene, air)
  // For the parts of the library that are built apart from this one (city.ts).
  stage.scene.userData.air = air
  ;(stage.scene.userData as LabSceneShares).daylight?.(air.horizon.getHSL({ h: 0, s: 0, l: 0 }, SRGBColorSpace).l / DAY)
  if (stage.sun) {
    stage.sun.userData.from = air.sun
    stage.sun.color.copy(seenBy(air.sunColor))
  }
  const material = new ShaderMaterial({
    vertexShader: SKY_VERTEX, fragmentShader: SKY_FRAGMENT, side: BackSide, depthWrite: false,
    uniforms: { grain: { value: noisePicture() }, top: { value: air.top }, horizon: { value: air.horizon }, sun: { value: air.sun }, sunColor: { value: air.sunColor }, clouds: { value: clouds }, stars: { value: stars }, time: { value: 0 }, disc: { value: 1 }, flash: { value: 0 }, flashFrom: { value: new Vector3(0, 1, 0) }, below: { value: 1 }, ground: { value: new Color(0, 0, 0) } },
  })
  const mesh = new Mesh(new SphereGeometry(1, 32, 20), material)
  mesh.frustumCulled = false
  mesh.renderOrder = -1
  mesh.userData.backdrop = true
  mesh.onBeforeRender = (_gl, scene) => {
    const { flash } = scene.userData as LabSceneShares
    // After a great blast the land is seen far out in its haze: under the horizon the sky keeps that colour, or the edge of the land stands against it.
    const below = scene.userData.seesFar ? 0 : 1
    if (material.uniforms.below!.value !== below) {
      material.uniforms.below!.value = below
      material.uniformsNeedUpdate = true
    }
    if (!flash || (flash.value === 0 && material.uniforms.flash!.value === 0)) return
    material.uniforms.flash!.value = flash.value
    ;(material.uniforms.flashFrom!.value as Vector3).copy(flash.from).sub(stage.camera.position).normalize()
    material.uniformsNeedUpdate = true
  }
  stage.scene.add(mesh)
  const { uniforms } = material
  if (clouds > 0) stage.onFrame((_dt, time) => { uniforms.time!.value = time })
  const lit = lightBySky(stage, material, mesh.geometry)
  const changing = changingSky(stage, { follow: lit.follow, air, clouds: uniforms.clouds as { value: number }, stars: uniforms.stars as { value: number } })
  ;(stage.scene.userData as LabSceneShares).sky = changing
  return { mesh, uniforms, change: changing.change, reset: changing.reset }
}

const WATER_VERTEX = `
attribute float foam; attribute float mud; attribute float stain; varying float vStain; attribute vec2 runs; attribute float deepness; attribute float shore; varying float vShore; varying vec3 place; varying vec3 facing; varying float vFoam; varying float vMud; varying vec2 vRuns; varying float vDeep;
uniform float time; uniform float crest;
${WAVES_GLSL}
void main() {
  vFoam = foam; vMud = mud; vRuns = runs; vDeep = deepness; vStain = stain; vShore = shore;
  vec4 w = modelMatrix * vec4(position, 1.0); vec3 n = normal;
  if (side > 0.0) {
    // The square's edge is calm, and the still sea round it lies beyond: both are level there.
    float h = waveAt(w.xz), e = side / 512.0;
    n = vec3(h - waveAt(w.xz + vec2(e, 0.0)), e, h - waveAt(w.xz + vec2(0.0, e)));
    w.y += h;
    vFoam = max(foam, clamp((length(n.xz) / e - crest) / crest, 0.0, 0.6));
  }
  facing = normalize(mat3(modelMatrix) * n); place = w.xyz; gl_Position = projectionMatrix * viewMatrix * w;
}`
const waterFragment = (small: boolean) => `
uniform float boil;
uniform sampler2D grain; uniform vec3 deep; uniform vec3 shallow; uniform vec3 silt; uniform vec3 top; uniform vec3 horizon; uniform vec3 sun; uniform vec3 sunColor; uniform float time; uniform float unit; uniform float fathom; uniform float still; uniform float film; uniform float ripples;
varying vec3 place; varying vec3 facing; varying float vFoam; varying float vMud; varying vec2 vRuns; varying float vDeep; varying float vStain;
uniform vec4 rings[${MOST_RINGS}]; uniform float metre;
// Where something came in (splash.ts): rings that run out from it, and the white water in its middle. xy is the place, z when, w its radius.
float ringsAt(vec2 p, inout vec2 slope) {
  float churn = 0.0;
  for (int i = 0; i < ${MOST_RINGS}; i++) {
    float age = time - rings[i].z, r = rings[i].w;
    if (r <= 0.0 || age < 0.0 || age > 7.0) continue;
    vec2 to = p - rings[i].xy; float d = length(to);
    float front = r + age * sqrt(9.8 * metre * r * 3.0), k = 3.1416 / r;
    float band = (d - front) / (r * 2.5), env = exp(-band * band) * exp(-age * 0.55);
    slope += to / max(d, 0.001) * cos((d - front) * k) * env * 0.85;
    float mid = d / (r * (1.6 + age * 1.1));
    churn = max(churn, max(exp(-mid * mid) * exp(-age * 0.7), smoothstep(0.5, 1.0, cos((d - front) * k * 0.5)) * env * 0.55));
  }
  return churn;
}
${WAVES_GLSL}
// The swell goes on past the square, where the sheet is too coarse to be bent by it: there it is in the light alone, and fades before it is finer than a dot.
vec2 swellBeyond(vec3 at, float far) {
  float t = clamp((side * 0.5 - max(abs(at.x), abs(at.z))) / (side * ${CALMS.toFixed(2)}), 0.0, 1.0);
  float out1 = (1.0 - t * t * (3.0 - 2.0 * t)) / (1.0 + far / (side * 2.0));
  vec2 tilt = vec2(0.0);
  for (int i = 0; i < ${MOST_WAVES}; i++) {
    float phase = dot(waves[i].xy, at.xz) - waves[i].z * time;
    tilt += waves[i].w * ${(SHARP).toFixed(2)} * pow(max(0.0, 0.5 + 0.5 * sin(phase)), ${(SHARP - 1).toFixed(2)}) * cos(phase) * waves[i].xy;
  }
  return tilt * out1;
}
const float TURN = 1.4;
vec2 slopeAt(vec2 p) { return (texture2D(grain, p * 1.7 + time * vec2(0.012, 0.008)).ba - 0.5) + (texture2D(grain, p * 5.3 - time * vec2(0.016, 0.021)).ba - 0.5) * 0.7; }
float laceAt(vec2 p) { return texture2D(grain, p * 4.0).r * 0.3 + texture2D(grain, p * 9.0 + 0.37).g * 0.4 + texture2D(grain, p * 23.0 + 0.71).r * 0.45; }
float laceIn(vec2 p, vec2 dx, vec2 dy) { return textureGrad(grain, p * 4.0, dx * 4.0, dy * 4.0).r * 0.3 + textureGrad(grain, p * 9.0 + 0.37, dx * 9.0, dy * 9.0).g * 0.4 + textureGrad(grain, p * 23.0 + 0.71, dx * 23.0, dy * 23.0).r * 0.45; }
${looksOf(small)}
void main() {
  if (vDeep < ${DRY.toFixed(3)}) {
    // Where the water has been, the land is left brown and wet, in patches.
    if (vStain < 0.05) discard;
    float patchy = laceAt(place.xz / unit * 0.6);
    gl_FragColor = vec4(silt * (0.22 + 0.4 * max(sun.y, 0.0)) * (0.7 + 0.6 * patchy), min(0.8, vStain) * smoothstep(0.1, 0.55, patchy + vStain * 0.3));${FINISH}
    return;
  }
  vec3 view = cameraPosition - place; float far = length(view); view /= far;
  vec3 up = normalize(facing);
  // On a steep face, such as a fall, the pattern goes up it: laid on from above it would be drawn out into threads. It is laid on from one side or the other
  // and not moved by how the face leans, or churned water high over the sea would show each of its triangles as a shard.
  vec3 q = place / unit, qx = dFdx(q), qy = dFdy(q);
  vec2 p = q.xz, dx = qx.xz, dy = qy.xz;
  if (up.y < 0.55) {
    if (abs(up.x) > abs(up.z)) { p = q.zy; dx = qx.zy; dy = qy.zy; } else { p = q.xy; dx = qx.xy; dy = qy.xy; }
  }
  // The pattern goes with the water, for a moment at a time: two of them take turns, so that neither is seen to start again.
  float t = time / TURN; vec2 phase = fract(vec2(t, t + 0.5)); float turn = abs(phase.x * 2.0 - 1.0);
  vec2 drift = vRuns * TURN / unit;
  vec2 pa = p - drift * (phase.x - 0.5), pb = p - drift * (phase.y - 0.5) + 0.43;
  vec2 slope = mix(slopeAt(pa), slopeAt(pb), turn);
  float speed = length(vRuns);
  // A flood is churned: the harder it runs, the rougher its face, in heaps as well as in ripples.
  slope *= ripples * (0.55 + 0.5 * min(1.0, speed / 6.0) + 0.9 * vMud * min(1.0, speed / 4.0)) / (1.0 + far / unit * 0.7);
  slope += mix(slopeAt(pa * 0.23), slopeAt(pb * 0.23), turn) * ripples * (vMud * 0.6 + 0.5 * min(1.0, speed / 5.0));
  float lace = mix(laceAt(pa), laceAt(pb), turn);
  // In metres: where this is, how deep, how fast it runs, and how much of the world one dot of the picture holds.
  vec2 at = place.xz / metre; float depth = vDeep / metre, race = speed / metre;
  float dot1 = max(length(fwidth(at)), 0.001);
  // Not carried by the current: moved by its speed times the time, places side by side drift ever further apart, and the water turns to noise. The ripples above
  // go with it, a moment at a time.
  slope += windAt(at, dot1) * ripples;
  if (side > 0.0) {
    // The foam of a swell is drawn out along its crests and torn across them.
    vec2 dir = normalize(waves[0].xy + vec2(1e-5, 0.0));
    vec2 q = vec2(dot(p, dir) * 2.6 - time * 0.02, dot(p, vec2(-dir.y, dir.x)) * 0.8);
    lace = mix(lace, laceAt(q) * 0.65 + laceAt(q * 2.7 + 0.19) * 0.45, 0.75);
  }
  float foam = max(vFoam, ringsAt(place.xz, slope) * 0.9);
  // Surf rolls up the shore of a sea. A flood that runs hard over land is brown with what it carries, and streaked with white: white all over, it lay on a town as snow.
  if (surf > 0.0) foam = max(foam, surf * surfAt(at, ${FAR_OFF.toFixed(1)} - vShore, depth, dot1) * 0.85);
  float flooding = smoothstep(0.05, 0.3, vStain);
  float torrent = flooding * smoothstep(1.0, 6.0, race);
  if (torrent > 0.0) foam = max(foam, torrent * (0.55 * smoothstep(0.58, 0.8, mix(laceIn(pa * 0.6, dx * 0.6, dy * 0.6), laceIn(pb * 0.6, dx * 0.6, dy * 0.6), turn))));
  vec2 beyond = side > 0.0 ? swellBeyond(place, far) : vec2(0.0);
  vec3 n = normalize(up - vec3(beyond.x, 0.0, beyond.y) + vec3(slope.x, 0.0, slope.y) + vec3(slope.x, 0.0, slope.y) * vFoam * 2.0);
  float fresnel = 0.02 + 0.98 * pow(1.0 - max(dot(n, view), 0.0), 5.0);
  vec3 r = reflect(-view, n); r.y = abs(r.y);
  vec3 mirror = mix(horizon, top, pow(r.y, 0.5));
  float thick = 1.0 - exp(-vDeep / fathom * 4.0);
  float light = 0.35 + 0.65 * max(dot(n, sun), 0.0);
  float through = pow(max(0.0, dot(view, -sun) * 0.5 + 0.5), 3.0) * smoothstep(0.1, 0.8, 1.0 - n.y) + max(0.0, 1.0 - n.y) * 0.5;
  vec3 body = mix(shallow, deep, thick) * light + shallow * through * 0.7;
  // The face of a great wave stands before the eye like a wall: it mirrors the dark sea before it and no sky, and one looks into the water. Under a grey sky
  // nothing else told a wave of twelve metres from a flat sea.
  float lean = length(up.xz) / max(up.y, 0.05);
  // One that stands metres over the still sea is as long as it is high, and its face leans little: it is told by less.
  float tall = flooding < 1.0 ? smoothstep(1.5, 6.0, (place.y - still) / metre) : 0.0;
  float wall = smoothstep(mix(0.06, 0.01, tall), mix(0.3, 0.09, tall), lean) * smoothstep(0.6, 2.5, depth) * (1.0 - flooding);
  // It stands so only before an eye that is low. From high above one looks down into the same deep water on it as beside it: as dark there, a front crossed the sea as a black bar.
  wall *= 1.0 - 0.85 * smoothstep(0.1, 0.7, view.y);
  body *= 1.0 - 0.5 * wall;
  mirror = mix(mirror, deep * (0.4 + 0.6 * light), 0.85 * wall);
  // Its edge is as ragged as the water is.
  float dirt = clamp(vMud * 1.25 + (lace - 0.55) * 1.6 * (1.0 - vMud) * step(0.02, vMud), 0.0, 1.0);
  // Muddy water is no flat paint: it swirls in clouds of soil, and is darker where it is deep.
  if (dirt > 0.0) {
    float swirl = mix(laceIn(pa * 0.17, dx * 0.17, dy * 0.17), laceIn(pb * 0.17, dx * 0.17, dy * 0.17), turn);
    vec3 soil = silt * (light + 0.12) * (0.45 + 1.1 * swirl) * (0.8 + 0.4 * lace) * (1.12 - 0.5 * thick);
    body = mix(body, soil, dirt * 0.92);
  }
  vec3 colour = mix(body, mirror, fresnel * (0.85 - 0.45 * dirt));
  colour += sunColor * pow(max(dot(r, sun), 0.0), 220.0) * 1.1 * (1.0 - dirt * 0.8);
  // Foam is torn, not a sheet: thin threads where there is little, and where there is most a churned white with darker hollows.
  float torn = clamp((lace - 0.55) * 2.6 + 0.5, 0.0, 1.0);
  float white = smoothstep(1.0 - foam, 1.5 - foam, torn + foam * 0.12) * smoothstep(0.02, 0.12, foam);
  // Its threads show well before it closes over, while they are wider than a dot of the picture.
  float threaded = smoothstep(0.06, 0.45, foam) * (1.0 - smoothstep(0.004, 0.02, max(abs(dx.x) + abs(dy.x), abs(dx.y) + abs(dy.y))));
  if (threaded > 0.0) white = max(white, mix(laceThreads(pa, dx, dy), laceThreads(pb, dx, dy), turn) * threaded * 0.85);
  vec3 froth = mix(mix(vec3(0.95), sunColor, 0.35), silt * 1.5, dirt * (0.45 + 0.25 * flooding)) * (0.4 + 0.5 * max(dot(n, sun), 0.0)) * (0.55 + 0.6 * torn);
  colour = mix(colour, froth, white * 0.94);
  colour = mix(colour, horizon, smoothstep(unit * 2.0, unit * 9.0, far) * 0.92);
  // Shallow clean water shows its bed, and so does the thin sheet at the edge of a muddy one.
  float clear = mix(mix(0.18, 0.45, clamp(vMud * 2.0, 0.0, 1.0)), 1.0, smoothstep(0.0, 0.9, thick));
  // Water is seen through less the deeper it is in metres, whatever the sea beside it, and hardly at all where it pours over land.
  clear = max(clear, 0.25 + 0.65 * (1.0 - exp(-depth / 0.9)));
  clear = max(clear, flooding * (0.62 + 0.25 * smoothstep(0.5, 3.0, race)));
  float muddy = vMud * 0.93 * smoothstep(film * 0.25, film * 1.5, vDeep);
  // The very edge is ragged, not the straight sides of the cells.
  float edge = max(0.0, vDeep + (mix(lace, laceAt(p * 2.3), 0.6) - 0.6) * film * 3.0 * step(vDeep, film * 4.0));
  float there = max(max(white, muddy), clear) * smoothstep(0.0, film * 1.6, edge);
  // Under water too thin to see, the ground it wetted is seen as it is where there is none.
  float wetted = min(0.8, vStain) * step(0.05, vStain) * (1.0 - smoothstep(film * 0.5, film * 3.0, vDeep)) * smoothstep(0.1, 0.55, lace + vStain * 0.3);
  // With no air the water boils off: it churns white, and thins away.
  colour = mix(colour, vec3(0.86, 0.9, 0.93) * (0.45 + 0.55 * max(dot(n, sun), 0.0)) * (0.7 + 0.6 * lace), min(1.0, boil * 1.6));
  there = mix(there, smoothstep(0.0, film, vDeep) * smoothstep(0.0, 1.0, lace + 1.0 - boil * 2.0), min(1.0, boil * 1.6));
  float both = there + wetted * (1.0 - there);
  vec3 under = silt * (0.22 + 0.4 * max(sun.y, 0.0)) * (0.7 + 0.6 * lace);
  gl_FragColor = vec4((colour * there + under * wetted * (1.0 - there)) / max(both, 0.001), both);${FINISH}
}`

const STAIN_LIFT = 0.12
/** So long water takes to boil off where there is no air, in seconds, and how often it is seen to spit meanwhile. */
const [BOILS, SPITS] = [4, 20]
const MOST_CELLS = 200

/** The sea, a lake or a flood: a square of moving water with a still sea round it to the horizon. */
function water(stage: LabStage, options: LabWaterOptions = {}) {
  const { size = 40, level = 0, ripples = 1, height, ground } = options
  const { cells, wide } = squaresOf(isSmall(), size, level, ground, (stage.scene.userData as LabSceneShares).gravity)
  const n = Math.max(16, Math.min(MOST_CELLS, Math.round(options.cells ?? cells)))
  const flow = ground ? shallowWater(size, n, level, ground) : null
  // The depth of the open sea here: what lies deeper than most of it looks as deep.
  const fathom = flow ? flow.depth.reduce((most, d) => Math.max(most, d), DRY) : size
  const air = airs.get(stage.scene)
  const haze = options.sky === undefined && air ? air.horizon : new Color(options.sky ?? '#bcd6e8')
  // A ground or a height of the page's own says where the surface is; only without them are there waves of the card's.
  const swell = flow || height ? [] : wavesOf(options.waves, stage.scene.userData.metre)
  const material = new ShaderMaterial({
    vertexShader: WATER_VERTEX, fragmentShader: waterFragment(isSmall()), transparent: true, side: DoubleSide,
    // A floor drawn at the very level of the sea lies under it.
    polygonOffset: true, polygonOffsetFactor: -1, polygonOffsetUnits: -24,
    uniforms: {
      grain: { value: noisePicture() }, deep: { value: toned(options.deep ?? '#06304a') }, shallow: { value: toned(options.shallow ?? '#2fa39c') }, silt: { value: new Color(options.mud ?? '#6b5a3f') }, top: { value: air?.top ?? haze }, horizon: { value: haze },
      sun: { value: air?.sun ?? new Vector3(0.5, 0.6, 0.4).normalize() }, sunColor: { value: air?.sunColor ?? new Color('#ffffff') }, time: { value: 0 }, boil: { value: 0 }, unit: { value: size / 2 }, fathom: { value: fathom }, still: { value: level }, film: { value: flow?.film ?? DRY }, ripples: { value: ripples },
      waves: { value: Array.from({ length: MOST_WAVES }, (_w, i) => new Vector4(...(swell[i] ?? [0, 0, 0, 0]))) }, side: { value: swell.length ? size : 0 }, crest: { value: STEEP }, surf: { value: isSea(flow, n) ? 1 : 0 },
    },
  })
  const splashes = splashesOn(stage)
  Object.assign(material.uniforms, { rings: { value: splashes.rings }, metre: { value: stage.scene.userData.metre ?? 1 } })
  const tops = new Float32Array(n * n)
  const hung = new Uint8Array(n * n)
  const carried = flow && carriedBy(flow, n, tops, () => !!(stage.scene.userData as LabSceneShares).land)
  const shares = stage.scene.userData as LabSceneShares
  const wreckage = flow && wreckageOn(stage.scene)
  const wash = flow && washOf(stage, wreckage!.spill)
  const standing = flow && standingIn(stage.scene, flow.block, () => coverOf(flow, size, n, shares), flow.narrow)
  const breaks = flow && frontSpray(stage)
  if (flow) ruinsOf(stage)
  // What stands in the water asks here: the cars of fx.city, which is a part of its own.
  if (flow && carried) {
    shares.water = feltIn(flow, size, n, tops, carried.runs)
    shares.displace = flow.displace
    shares.bed = { size, cells: n, land: flow.land, get fresh() { return flow.fresh }, relay: flow.relay }
    shares.barrier = flow.block
    shares.unsettled = () => flow.unsettled
  }
  shares.splash = splashes.splash
  /** The same where nothing flows: a sea that only swells, and the still one beyond the square. */
  shares.sea = (x, z) => {
    const c = (v: number) => (v + size / 2) / (size / (n - 1))
    const [a, b] = [c(x), c(z)]
    const inside = !flow && a >= 0 && b >= 0 && a < n - 1 && b < n - 1
    const top = swell.length ? level + waveAt(swell, x, z, now) * calmAt(size, x, z) : inside ? between(tops, n, a, b) : level
    return { top, depth: boiled < 1 ? fathom : 0, land: top - fathom, runX: 0, runZ: 0, flood: false }
  }
  const geometry = new PlaneGeometry(size, size, n - 1, n - 1).rotateX(-Math.PI / 2)
  const at = geometry.attributes.position as BufferAttribute
  const normal = geometry.attributes.normal as BufferAttribute
  const deepness = new BufferAttribute(new Float32Array(n * n).fill(fathom), 1)
  // How near dry land each cell of a sea is, for its surf: nothing, which a geometry without it also says, is the open sea.
  const [shore, offLand] = [new BufferAttribute(new Float32Array(n * n), 1), new Float32Array(n * n)]
  const surfing = material.uniforms.surf!.value > 0
  const own = {
    foam: new BufferAttribute(carried?.foam ?? new Float32Array(n * n), 1), mud: new BufferAttribute(carried?.mud ?? new Float32Array(n * n), 1),
    runs: new BufferAttribute(carried?.runs ?? new Float32Array(n * n * 2), 2), stain: new BufferAttribute(new Float32Array(n * n), 1), deepness, shore,
  }
  for (const [name, attribute] of Object.entries(own)) geometry.setAttribute(name, attribute)
  const mesh = new Mesh(geometry, material)
  mesh.frustumCulled = false
  // A sky that is made after the water, by the page or by the land, is the one it lies under all the same.
  if (!air) mesh.onBeforeRender = () => {
    const late = airs.get(stage.scene)
    if (!late || material.uniforms.sun!.value === late.sun) return
    const seen = options.sky === undefined ? { top: late.top, horizon: late.horizon } : {}
    for (const [name, value] of Object.entries({ ...seen, sun: late.sun, sunColor: late.sunColor })) material.uniforms[name]!.value = value
    material.uniformsNeedUpdate = true
  }
  mesh.renderOrder = 1

  const round = seaRound(size, n, level, fathom, flow, () => shares.land)
  mesh.userData.water = true
  const sea = new Mesh(round.geometry, material)
  sea.frustumCulled = false
  sea.userData.backdrop = true
  stage.scene.add(mesh, sea)

  const cell = size / (n - 1)
  const calm = Float32Array.from(tops, (_v, i) => { const t = Math.min(1, (size / 2 - Math.max(Math.abs(at.getX(i)), Math.abs(at.getZ(i)))) / (size * CALMS)); return t * t * (3 - 2 * t) })
  const ashore = (depth: Float32Array) => runAshore(n, depth, tops, (j) => [own.foam.getX(j), own.mud.getX(j)], (i, foam, mud) => {
    deepness.setX(i, 2 * DRY)
    own.foam.setX(i, foam)
    own.mud.setX(i, mud)
  }, cell)
  /** A river runs on in water that lies still: what is added here is seen to go by, and carries what floats. */
  const drift = () => {
    const current = shares.land?.current
    if (!current) return
    for (let i = 0; i < tops.length; i++) {
      if (flow!.depth[i]! <= DRY) continue
      const way = current(at.getX(i), at.getZ(i))
      own.runs.array[2 * i] += way.x
      own.runs.array[2 * i + 1] += way.z
    }
  }
  const e = size / 2
  const turns = turnsOf(isSmall() && wide)
  let now = 0
  let drawn = false
  let boiled = 0
  let dug = 0
  /** Whether there is none left. Where there is no air it spits as it boils, and then it is gone: nothing floats or wades in it. */
  function boils(dt: number): boolean {
    const was = boiled
    boiled = airless(shares) ? Math.min(1, boiled + dt / BOILS) : 0
    material.uniforms.boil!.value = boiled
    if (boiled > 0 && boiled < 1 && Math.random() < SPITS * dt) splashes.splash({ x: (Math.random() - 0.5) * size, y: level, z: (Math.random() - 0.5) * size, speed: size / 8, radius: size / 80 })
    mesh.visible = sea.visible = boiled < 1
    if (boiled >= 1 && was < 1 && flow) {
      flow.depth.fill(0)
      tops.set(flow.land)
    }
    return boiled >= 1
  }
  const update = (dt: number, time: number) => {
    if (drawn && boils(dt)) return
    now = time
    material.uniforms.time!.value = time
    material.uniforms.metre!.value = shares.metre ?? 1
    // Still water moves only in its shader.
    if (drawn && !flow && !height) return
    // The city may be made after its sea.
    if (flow) {
      const metre = shares.metre ?? shares.land?.metre
      material.uniforms.film!.value = flow.film = filmOf(size, metre)
      if (metre) flow.metre = metre
      // Only a world sets it: without one a page's waves cross its square in the time they were written for, whatever its city's scale.
      if (shares.gravity) flow.gravity = shares.gravity
    }
    if (drawn) standing?.step(dt, time)
    // Water runs into a crater, and off what was thrown up.
    const holes = (shares.land?.dug ?? 0) + (shares.city?.ground.dug ?? 0)
    if (holes !== dug) { dug = holes; flow?.redig() }
    const { flow: flows, look } = turns.next(dt)
    flow?.advance(flows)
    wash?.step(dt)
    // A calm sea is as it was drawn: it is not worked out again, nor sent to the card.
    if (drawn && flow?.still && carried!.still) return void wreckage?.step(dt)
    if (drawn && look === null) return void wreckage?.step(dt)
    const seen = look ?? 0
    drawn = true
    if (flow) {
      const { depth, floor, land } = flow
      // Over a wall it stands on the wall.
      for (let i = 0; i < tops.length; i++) tops[i] = (depth[i]! > DRY ? floor[i]! : land[i]!) + depth[i]!
      deepness.array.set(depth)
    } else {
      for (let i = 0; i < tops.length; i++) tops[i] = level + (height ? height(at.getX(i), at.getZ(i), time) * calm[i]! : 0)
    }
    if (surfing) {
      offShore(n, cell / (shares.metre ?? 1), flow!.film, flow!.depth, offLand)
      for (let i = 0; i < offLand.length; i++) shore.setX(i, FAR_OFF - offLand[i]!)
    }
    carried?.update(seen)
    if (carried) drift()
    // The front of a flood breaks, and what it brought down floats on it (ADR-0210).
    if (carried) churn({ n, cell, film: flow!.film, depth: flow!.depth, rest: flow!.rest, runs: carried.runs, tops, gravity: flow!.gravity, foam: carried.foam, made: carried.made, dt: seen })
    wreckage?.step(dt)
    if (carried && seen > 0) breaks?.step(seen, { n, size, cell, rest: flow!.rest, film: flow!.film, gravity: flow!.gravity, foam: carried.made, depth: flow!.depth, runs: carried.runs, tops, drowned: flow!.drowned })
    if (flow) { offCliffs(n, cell, flow.film, flow.depth, tops, hung); ashore(flow.depth) }
    const [places, normals, stains, foams] = [at.array, normal.array, own.stain.array, own.foam.array]
    const [depths, land, floor, film] = flow ? [flow.depth, flow.land, flow.floor, flow.film] : [null, null, null, 0]
    const kept = FOAM_KEPT ** seen
    for (let i = 0, z = 0; z < n; z++) for (let x = 0; x < n; x++, i++) {
      // Beside dry land the water is level with itself, not with the hill.
      const top = tops[i]!
      const right = x < n - 1 && (!depths || depths[i + 1]! > DRY) ? tops[i + 1]! : top
      const left = x > 0 && (!depths || depths[i - 1]! > DRY) ? tops[i - 1]! : top
      const front = z < n - 1 && (!depths || depths[i + n]! > DRY) ? tops[i + n]! : top
      const back = z > 0 && (!depths || depths[i - n]! > DRY) ? tops[i - n]! : top
      const dx = (right - left) / (2 * cell)
      const dz = (front - back) / (2 * cell)
      const steep = dx * dx + dz * dz
      const long = 1 / Math.sqrt(1 + steep)
      normals[3 * i] = -dx * long
      normals[3 * i + 1] = long
      normals[3 * i + 2] = -dz * long
      if (!carried || !depths) {
        places[3 * i + 1] = top
        foams[i] = Math.min(MOST_FOAM, Math.max(foams[i]! * kept, (Math.sqrt(steep) - STEEP) / STEEP))
        continue
      }
      const stain = carried.stain[i]!
      const deep = depths[i]!
      // What is left on the land, or lies on it as a film, is a little over it, or the land's finer shape hides it in pieces.
      const wet = !hung[i] && stain > 0 && (deep > DRY ? deep < film && floor[i] === land[i] : onLand(top, land[i]!, cell))
      // Where it is drawn under the land its stain is not: between the two it stood off the ground as a brown sheet.
      stains[i] = wet || deep > DRY ? stain : 0
      // Less the deeper it is, or the water jumped by all of that as it grew past a film; and never by more than a film: by a share of the cell alone it stood 7 m
      // over the land of a wide scene, and the edge of the water rose as it ran off.
      places[3 * i + 1] = wet ? Math.max(top, land[i]!) + Math.min(cell * STAIN_LIFT, film) * (1 - Math.min(1, deep / film)) : top
    }
    // Without a ground that it flows over, nothing but the surface and its foam ever changes: the rest is not sent to the card again.
    for (const a of flow ? [at, normal, ...Object.values(own)] : [at, normal, own.foam]) a.needsUpdate = true
    if (carried) round.update(tops, carried)
  }
  update(0, 0)
  stage.onFrame(update)
  const heightAt = (x: number, z: number) => (swell.length ? level + waveAt(swell, x, z, now) * calmAt(size, x, z) : between(tops, n, (x + e) / cell, (z + e) / cell))
  return {
    mesh, uniforms: material.uniforms,
    /** The height of the surface at a place, for what floats. */
    heightAt,
    /** Makes an object ride the surface: it rises, tips and rolls with it, and leaves white water behind where it moves. */
    float: floatsOn(stage, heightAt, level),
    depthAt: (x: number, z: number) => (flow ? flow.depth[flow.indexOf(x, z)]! : boiled < 1 ? size : 0),
    push: (x: number, z: number, radius: number, amount: number) => flow?.push(x, z, radius, amount),
    wave: (side: LabWaterSide, tall: number, width?: number) => flow?.wave(side, tall, width),
    block: (x: number, z: number, width: number, deep: number, turn?: number, top?: number) => flow?.block(x, z, width, deep, turn, Number.isFinite(top) ? top : undefined),
    fill: (x: number, z: number, width: number, deep: number, to: number, turn?: number) => flow?.fill(x, z, width, deep, to, turn),
    /** Drawn at once, since a paused stage does not call for the next step. */
    reset() { turns.reset(); flow?.reset(); carried?.reset(); wash?.reset(); wreckage?.reset(); breaks?.reset(); splashes.clear(); own.foam.array.fill(0); boiled = 0; material.uniforms.boil!.value = 0; mesh.visible = sea.visible = true; update(0, now) },
  }
}

/** Sunlit snow, sand and white walls stay below this; a white flash or a lamp of emissiveIntensity 2 is above it. */
const PALE_GLOWS = 1.8
const glow = (gl: WebGLRenderer, scene: Scene, camera: PerspectiveCamera, width: number, height: number) => makeRig(gl, scene, camera, { bloom: true, occlusion: false, pale: PALE_GLOWS }, width, height)

Object.assign(globalThis, { fx: { sky, water, liquid, particles, burst, strike, bombs: BOMBS, texture, noise, glow, surface, box, fit, weather, beam } })
// The stage's own, and no name for a page.
Object.assign(globalThis, { labShade: shade })
