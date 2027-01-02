import { Color, DataTexture, DoubleSide, FloatType, MeshDepthMaterial, MeshStandardMaterial, RGBAFormat, Vector2 } from 'three'
import { packedGrain } from '../looks/grain'
import type { CityLook, CityTable } from '../../types/lab/city'

// How a city looks (ADR-0192): windows, shop fronts, glass and roofs worked out for each point from the metres it stands at, so no picture of a wall is needed and it is as sharp from near as from far;
// only a faint grain of a photograph is laid over it. What was done to a building is in a small table that both the picture and the shadows read.

const ACROSS = 64
/** Numbers a building has: harm, the share of it that stands, how far it leans along x and z for each metre of height, then a colour and how much of it, then what is whole and black of it, how high its foot
 * lies and how far its walls go down below that (hills/feet.ts). */
const ROWS = 3

export function tableOf(count: number): CityTable {
  const high = Math.max(1, Math.ceil(count / ACROSS)) * ROWS
  const data = new Float32Array(ACROSS * high * 4)
  const texture = new DataTexture(data, ACROSS, high, RGBAFormat, FloatType)
  const at = (who: number, row: number) => ((Math.floor(who / ACROSS) * ROWS + row) * ACROSS + (who % ACROSS)) * 4
  const table: CityTable = {
    texture,
    set(who, ...four) { data.set(four, at(who, 0)); texture.needsUpdate = true },
    tint(who, color) { data.set(color ? [color.r, color.g, color.b, 1] : [0, 0, 0, 0], at(who, 1)); texture.needsUpdate = true },
    wear(who, held, char) { data.set([held, char], at(who, 2)); texture.needsUpdate = true },
    foot(who, { lift, skirt }) { data.set([lift, skirt], at(who, 2) + 2); texture.needsUpdate = true },
    // Where a house stands is no harm that was done to it.
    clear() { for (let who = 0; who < count; who++) { data.set([0, 1, 0, 0], at(who, 0)); data.fill(0, at(who, 1), at(who, 1) + 4); data.fill(0, at(who, 2), at(who, 2) + 2) } texture.needsUpdate = true },
  }
  table.clear()
  return table
}

const PLACE = `
attribute vec4 foot; uniform sampler2D table; uniform vec2 sway;
vec4 tableAt(float row) { int who = int(foot.w + 0.5); return texelFetch(table, ivec2(who % ${ACROSS}, (who / ${ACROSS}) * ${ROWS} + int(row)), 0); }`
// A building goes down into its own rubble and leans as it does; in a quake what is high sways most.
const MOVE = `
vec4 done = tableAt(0.0), worn = tableAt(2.0);
if (position.y < 0.01) transformed.y -= worn.w;
transformed.xz += done.zw * transformed.y + sway * pow(max(transformed.y, 0.0) / 100.0, 1.5);
transformed.y -= (1.0 - done.y) * foot.z;`
/** Last of all, or what sways and leans by its height would go by how high the hill is. */
const LIFT = `
transformed.y += worn.z;`

const PARTS = `
varying vec2 vWall; varying vec4 vLook; varying vec4 vDone; varying vec4 vTint; varying vec4 vWear; varying vec3 vWorld; varying float vStreet;`
export const HELP = `
float h1(vec2 p) { vec3 q = fract(vec3(p.xyx) * 0.1031); q += dot(q, q.yzx + 33.33); return fract((q.x + q.y) * q.z); }
float n2(vec2 p) { vec2 i = floor(p), f = fract(p); f = f * f * (3.0 - 2.0 * f); return mix(mix(h1(i), h1(i + vec2(1, 0)), f.x), mix(h1(i + vec2(0, 1)), h1(i + vec2(1, 1)), f.x), f.y); }
// How much of a pixel lies in the part a to b of a pattern that repeats every 1: sharp from near, its mean from afar.
float bar(float x, float a, float b, float w) { w = max(w, 1e-4); float lo = x - 0.5 * w, hi = x + 0.5 * w; vec2 c = vec2(floor(lo), floor(hi));
  return clamp((c.y * (b - a) + clamp(hi - c.y, a, b) - (c.x * (b - a) + clamp(lo - c.x, a, b))) / w, 0.0, 1.0); }
`

// The room behind a pane, which no geometry holds (van Dongen's interior mapping): the line of sight is followed from the pane to the first of the walls, floor
// or ceiling of a box as wide as the bay and as high as the storey. `at`: where on the pane, in metres; `ray`: along the wall, up, and inwards.
const ROOM = `
vec3 roomBehind(vec2 at, vec3 ray, vec2 size, float one) {
  ray = vec3(abs(ray.x) < 1e-4 ? 1e-4 : ray.x, abs(ray.y) < 1e-4 ? 1e-4 : ray.y, max(ray.z, 0.05));
  vec3 reach = vec3((ray.x > 0.0 ? size.x - at.x : -at.x) / ray.x, (ray.y > 0.0 ? size.y - at.y : -at.y) / ray.y, (3.5 + 2.0 * one) / ray.z);
  float t = min(min(reach.x, reach.y), reach.z);
  vec3 hit = vec3(at, 0.0) + ray * t;
  vec3 paint2 = mix(mix(vec3(0.42, 0.36, 0.28), vec3(0.25, 0.30, 0.34), step(0.5, fract(one * 31.0))), vec3(0.45, 0.43, 0.40), step(0.75, fract(one * 57.0)));
  vec3 see;
  if (t == reach.y) see = ray.y > 0.0 ? vec3(0.55) : vec3(0.16, 0.10, 0.06);
  else if (t == reach.x) see = paint2 * 0.7;
  // Something stands against the far wall: a cupboard, a bed or a table.
  else see = paint2 * (hit.y < 0.9 && abs(hit.x / size.x - fract(one * 11.0)) < 0.3 ? 0.35 : 1.0);
  // Daylight comes in at the pane and is less the farther in.
  return see * mix(0.55, 0.14, clamp(hit.z / 4.0, 0.0, 1.0));
}
`

/** From this height on a building may have its windows in bands from side to side, in metres. */
const BANDED = 14
const PAINT = `
  // The grain of photographs of what it is made of, by the metres of the wall or of the roof (looks/grain.ts): render, stone, felt and gravel.
  vec4 grains = texture2D(photo, (vLook.y > 1.5 ? vWorld.xz / unit : vWall) / 3.0) * 1.992;
  glassy = 0.0; mirror = vec3(0.0); lamps = vec3(0.0);
  float run = vLook.x, kind = vLook.y, seed = vLook.z, top = vLook.w, harm = vDone.x, up = vWall.y;
  vec3 wall = mix(diffuseColor.rgb, vTint.rgb, vTint.a);
  // Nothing that stands in the air for years keeps its full colour.
  wall = mix(vec3(dot(wall, vec3(0.3, 0.55, 0.15))), wall, 0.8);
  // By its colour a wall is of brick, which is red, of blocks of stone, which are pale or grey, or rendered.
  float ruddy = smoothstep(1.55, 2.0, wall.r / max(wall.g, 0.01)), blocks1 = kind < 0.5 ? (1.0 - ruddy) * step(0.55, fract(seed * 41.3)) : 0.0;
  vec2 unit1 = ruddy > 0.5 ? vec2(0.225, 0.075) : vec2(0.72, 0.34), course = vWall / unit1, soft1 = fwidth(vWall) / unit1;
  course.x += 0.5 * mod(floor(course.y), 2.0);
  if (kind < 0.5) {
    float laid1 = max(ruddy, blocks1), seen1 = 1.0 - smoothstep(0.25, 0.8, max(soft1.x, soft1.y)), joint = max(bar(course.x, 0.0, ruddy > 0.5 ? 0.05 : 0.02, soft1.x), bar(course.y, 0.0, ruddy > 0.5 ? 0.14 : 0.04, soft1.y));
    wall *= mix(grains.r, grains.g, laid1) * (1.0 + laid1 * seen1 * (ruddy > 0.5 ? 0.34 : 0.16) * (h1(floor(course) + seed * 17.0) - 0.5));
    wall = mix(wall, ruddy > 0.5 ? vec3(0.34, 0.31, 0.27) : wall * 0.62, joint * laid1 * (ruddy > 0.5 ? 0.55 : 0.6));
  } else if (kind > 1.5) wall *= mix(grains.b, grains.a, step(0.6, fract(seed * 13.9)) * step(kind, 2.5));
  vec3 base = wall;
  float manner = isGlassKind(kind) ? 0.9 : fract(seed * 23.7);
  bool isWall = kind < 1.5, isGlass = kind > 0.5 && kind < 1.5, isRoof = kind > 1.5 && kind < 2.5;
  // How far it has broken up: all the way, unless it is still on its way down.
  float broke = 1.0 - vWear.x;
  if (harm > 0.45 && broke > 0.02) {
    // What is not wall goes piece by piece as the house comes down, not all at once.
    if (!isWall && h1(floor(vWorld.xz / (unit * 3.0)) + seed * 19.0) < smoothstep(0.03, 0.75, broke)) discard;
  }
  if (harm > 0.45 && isWall) {
    // What is left ends in a torn edge, which takes no more than half of what stands: of a low house nothing else would be left.
    float whole1 = top * 0.12 + 7.0, torn = min(1.0, vDone.y * top * 0.55 / whole1) * smoothstep(0.0, 0.8, broke);
    if (up > top - torn * ((top * 0.12 + 5.0) * n2(vec2(vWall.x * 0.35 + seed * 91.0, 3.0)) + 2.0 * h1(vec2(floor(vWall.x / 2.5), seed * 40.0)))) discard;
  }
  float streak = n2(vec2(vWall.x * 0.6 + seed * 37.0, up * 0.05)) * 0.5 + n2(vec2(vWall.x * 3.0, up * 0.25 + seed * 9.0)) * 0.5;
  // What carries a house on a slope has no windows.
  if (isWall && up < 0.0) wall *= 0.78;
  if (isWall && run > 2.2 && up >= 0.0) {
    float storey = isGlass ? 3.8 : 3.0 + 0.5 * fract(seed * 5.3), bay = isGlass ? 1.7 : 2.4 + 1.3 * fract(seed * 9.1), g = isGlass ? fract(seed * 3.7) : 0.38 + 0.26 * fract(seed * 3.7);
    // Bands of windows from side to side, or piers that run up between them, or each in its own hole.
    // Bands are for what is high: a cottage has windows.
    if (manner < 0.2 && top > ${BANDED.toFixed(1)}) g = 0.97;
    float bays = max(1.0, floor(run / bay + 0.5)), bx = vWall.x / run * bays, fy = up / storey, wx = fwidth(bx), wy = fwidth(fy);
    float shops = step(12.0, top) * (1.0 - smoothstep(4.0, 4.0 + max(0.05, fwidth(up)), up));
    vec2 a = isGlass ? vec2(0.03, 0.97) : vec2(0.5 - g * 0.5, 0.5 + g * 0.5), b = isGlass ? vec2(0.02, mix(0.7, 0.97, g)) : vec2(0.26, 0.82);
    float win = bar(bx, a.x, a.y, wx) * bar(fy, b.x, b.y, wy);
    float pane = bar(bx, a.x + 0.035, a.y - 0.035, wx) * bar(fy, b.x + 0.025, b.y - 0.03, wy);
    if (!isGlass) pane *= 1.0 - 0.8 * bar(bx, 0.48, 0.52, wx) * (1.0 - smoothstep(0.2, 0.5, wx));
    float edge = smoothstep(top - 0.9, top - 0.8, up), shop = bar(bx, 0.06, 0.94, wx) * smoothstep(0.5, 0.6, up) * (1.0 - smoothstep(3.1, 3.2, up));
    float pier = manner > 0.2 && manner < 0.48 ? 1.0 - bar(bx, a.x, a.y, wx) : 0.0, under = manner > 0.2 && manner < 0.48 ? bar(bx, a.x, a.y, wx) * (1.0 - bar(fy, b.x, b.y, wy)) : 0.0;
    float ledge = manner > 0.62 && !isGlass ? bar(up / (storey * 4.0), 0.0, 0.035, fwidth(up) / (storey * 4.0)) : 0.0;
    win = mix(win * (1.0 - edge), shop, shops); pane = mix(pane * (1.0 - edge), shop, shops);
    float far = smoothstep(0.35, 0.9, max(wx, wy)), one = mix(h1(vec2(floor(bx), floor(fy)) + seed * 113.0 + run), 0.5, far), fx1 = fract(bx), fy1 = fract(fy);
    // The reveal of a window: dark under its head and at one side, light on its sill.
    float reveal = (1.0 - far) * win * (smoothstep(b.y - 0.13, b.y, fy1) * 0.6 + smoothstep(a.x + 0.09, a.x, fx1) * 0.35);
    float sill = isGlass ? 0.0 : (1.0 - far) * (1.0 - win) * (1.0 - shops) * bar(bx, a.x - 0.05, a.y + 0.05, wx) * bar(fy, b.x - 0.06, b.x, wy);
    wall *= (0.80 + 0.32 * streak) * (1.0 - (1.0 - win) * (1.0 - far) * bar(fy, 0.0, 0.06, wy) * 0.10);
    wall *= (1.0 + 0.10 * pier - 0.26 * under * (1.0 - shops)) * (1.0 + 0.16 * ledge);
    // Over each shop hangs its sign, or a blind in its colour.
    float shopOne = h1(vec2(floor(bx / 3.0), seed * 61.0)), sign1 = shops * smoothstep(3.15, 3.25, up) * (1.0 - smoothstep(3.95, 4.0, up)) * bar(bx / 3.0, 0.03, 0.97, wx / 3.0);
    vec3 paint1 = shopOne < 0.2 ? vec3(0.30, 0.05, 0.04) : shopOne < 0.4 ? vec3(0.04, 0.10, 0.16) : shopOne < 0.55 ? vec3(0.05, 0.13, 0.07) : shopOne < 0.7 ? vec3(0.42, 0.33, 0.16) : shopOne < 0.85 ? vec3(0.05) : vec3(0.42, 0.40, 0.36);
    // Rain leaves streaks under the sills and soot at the foot.
    wall *= 1.0 - 0.16 * smoothstep(0.55, 0.9, n2(vec2(vWall.x * 2.2 + seed * 11.0, up * 0.07))) * (isGlass ? 0.0 : 1.0);
    wall = mix(wall, wall * 1.22, sill) * (1.0 - 0.11 * edge) * (isGlass ? 1.0 : mix(1.0, 0.72, shops));
    wall = mix(wall, paint1 * (0.8 + 0.4 * streak), sign1);
    vec3 inside = mix(vec3(0.045, 0.055, 0.065), vec3(0.36, 0.34, 0.30), smoothstep(0.72, 0.95, one) * 0.8 * step(fract(one * 17.0), fy1));
    float broken = step(h1(vec2(floor(bx), floor(fy)) * 1.7 + seed * 7.0), harm * 1.6);
    float whole = pane * (1.0 - broken);
    vec3 sight = normalize(vWorld - cameraPosition), out1 = normalize(inverseTransformDirection(normalize(vNormal), viewMatrix));
    if (dot(out1, sight) > 0.0) out1 = -out1;
    // Near enough to tell, a window looks into its room.
    float near2 = (1.0 - step(0.5, low)) * (1.0 - smoothstep(0.06, 0.16, max(wx, wy))), lit = 1.0;
    vec3 along = (dFdx(vWorld) * dFdy(vWall).y - dFdy(vWorld) * dFdx(vWall).y) * sign(dFdx(vWall).x * dFdy(vWall).y - dFdy(vWall).x * dFdx(vWall).y);
    if (near2 > 0.0) { vec3 room = roomBehind(vec2(fx1 * run / bays, fy1 * storey), vec3(dot(sight, normalize(along)), sight.y, -dot(sight, out1)), vec2(run / bays, storey), one); inside = mix(inside, mix(room, inside, step(fract(one * 17.0), fy1) * smoothstep(0.72, 0.95, one)), near2); lit = mix(1.0, 0.35 + 2.0 * dot(room, vec3(0.33)), near2); }
    diffuseColor.rgb = mix(mix(wall, wall * 0.55, win), mix(inside, vec3(0.012), broken), pane) * (1.0 - reveal);
    // Every pane hangs a little out of true, so that a wall of glass is not one mirror.
    vec3 r = reflect(sight, normalize(out1 + (vec3(one, fract(one * 7.0), fract(one * 13.0)) - 0.5) * 0.05 * (1.0 - far)));
    float skyline = 0.10 + 0.22 * n2(vec2(atan(r.x, r.z) * 9.0, 1.0)) + 0.10 * n2(vec2(atan(r.x, r.z) * 40.0, 2.0));
    mirror = mix(skyLow * 0.22, mix(skyLow, skyTop, pow(clamp(r.y, 0.0, 1.0), 0.55)), smoothstep(skyline - 0.02, skyline + 0.03, r.y + clamp(up / 160.0, 0.0, 0.3)));
    if (isGlass) mirror *= mix(vec3(1.0), wall * 1.6, 0.6);
    glassy = whole * mix(0.10 + 0.9 * pow(1.0 - abs(dot(out1, sight)), 4.0), 1.0, isGlass ? 0.42 : 0.12);
    lamps = night * whole * step(0.55, fract(one * 29.0)) * mix(vec3(1.0, 0.72, 0.38), vec3(0.75, 0.88, 1.0), step(0.8, fract(one * 53.0))) * (0.5 + one) * 1.1 * lit;
    // A house that was harmed has no power.
    lamps *= 1.0 - smoothstep(0.1, 0.35, harm);
    if (low > 0.5) { diffuseColor.rgb = base * (1.0 - 0.45 * win); glassy = 0.0; }
  } else if (low > 0.5) {
    diffuseColor.rgb = base;
  } else if (isRoof) {
    float grit = n2(vWorld.xz * 3.0 + seed * 50.0) * 0.5 + n2(vWorld.xz * 19.0) * 0.5;
    vec2 r1 = vec2(vWorld.x * 0.95 + vWorld.z * 0.31, vWorld.z * 0.95 - vWorld.x * 0.31) / unit;
    float px1 = length(fwidth(r1)), near1 = 1.0 - smoothstep(0.25, 1.2, px1);
    // Flat ones are felt in strips, with patches of repair and standing water; laid ones have rows of tiles.
    if (abs(normalize(cross(dFdx(vWorld), dFdy(vWorld))).y) > 0.97) {
      float strip1 = floor(r1.x / 5.0), patch2 = h1(floor(r1 / vec2(5.0, 9.0)) + seed * 30.0);
      wall *= 0.86 + 0.2 * h1(vec2(strip1, seed * 9.0)) - 0.16 * step(0.82, patch2) - 0.24 * smoothstep(0.6, 0.78, n2(r1 * 0.13 + seed * 20.0));
      wall *= 1.0 - 0.3 * near1 * max(bar(r1.x / 5.0, 0.0, 0.03, px1 / 5.0), bar(r1.y / 9.0, 0.0, 0.02, px1 / 9.0));
    } else wall *= (0.86 + 0.26 * h1(floor(vec2(r1.x / 0.6, up / 0.35)))) * (1.0 - 0.28 * near1 * bar(up / 0.35, 0.0, 0.2, fwidth(up) / 0.35));
    diffuseColor.rgb = wall * (0.74 + 0.45 * grit);
  } else diffuseColor.rgb = wall * (0.8 + 0.32 * streak) * (1.0 - 0.4 * bar(up / 0.4, 0.0, 0.3, fwidth(up) / 0.4) * step(0.5, fract(seed * 77.0)));
  // What is broken is grey with its own dust; black is what has burnt, and only as long as it has.
  diffuseColor.rgb = mix(diffuseColor.rgb, vec3(0.20, 0.175, 0.15), clamp(harm * broke * (0.3 + 0.5 * streak), 0.0, 0.62));
  diffuseColor.rgb = mix(diffuseColor.rgb, vec3(0.055, 0.048, 0.042), clamp(vWear.y * (0.75 + 0.7 * streak), 0.0, 0.95));
  // The inner side of the edge of a roof is a wall too; what else is seen from behind is the inside of a ruin.
  if (!gl_FrontFacing && ((harm > 0.45 && broke > 0.02) || up < top - 1.2)) { // Its own walls seen from inside, in shade: one grey for every house made what was left of them a slab.
    diffuseColor.rgb = mix(mix(wall * 0.45, vec3(0.13, 0.115, 0.10), 0.35), vec3(0.04, 0.035, 0.03), vWear.y); glassy = 0.0; lamps = vec3(0.0); }
  // Less light reaches the foot of a street.
  diffuseColor.rgb *= mix(0.62, 1.0, smoothstep(0.0, 14.0, up));`

export function lookOf(table: CityTable, air: { top: Color; horizon: Color }, metre: number): CityLook {
  const night = { value: 0 }
  const low = { value: 0 }
  const sway = { value: new Vector2() }
  const moved = { table: { value: table.texture }, sway }
  const walls = new MeshStandardMaterial({ vertexColors: true, roughness: 0.88, side: DoubleSide })
  walls.onBeforeCompile = (s) => {
    Object.assign(s.uniforms, moved, { night, low, photo: { value: packedGrain('wall') }, unit: { value: metre }, skyTop: { value: air.top }, skyLow: { value: air.horizon } })
    s.vertexShader = s.vertexShader.replace('#include <common>', `#include <common>${PLACE}\nattribute vec2 wall; attribute vec4 look;${PARTS}`)
      .replace('#include <begin_vertex>', `#include <begin_vertex>\nvWall = wall; vLook = look;${MOVE}\nvWall.y = position.y < 0.01 && look.x > 0.0 ? vWall.y - worn.w : vWall.y; vDone = done; vTint = tableAt(1.0); vWear = worn; vStreet = done.y > 0.0 ? transformed.y + worn.w : -1.0;${LIFT} vWorld = (modelMatrix * vec4(transformed, 1.0)).xyz;`)
    s.fragmentShader = s.fragmentShader.replace('#include <common>', `#include <common>\nuniform vec3 skyTop; uniform vec3 skyLow; uniform float night; uniform float low; uniform float unit; uniform sampler2D photo;${PARTS}${HELP}${ROOM}\nbool isGlassKind(float k) { return k > 0.5 && k < 1.5; }\nfloat glassy; vec3 mirror; vec3 lamps;`)
      .replace('#include <color_fragment>', `#include <color_fragment>\nif (vStreet < -0.5) discard;${PAINT}`)
      .replace('#include <roughnessmap_fragment>', '#include <roughnessmap_fragment>\nroughnessFactor = mix(roughnessFactor, 0.25, glassy);')
      .replace('#include <opaque_fragment>', 'outgoingLight = mix(outgoingLight, mirror, glassy * (1.0 - night * 0.8)) + lamps;\n#include <opaque_fragment>')
  }
  const shadow = new MeshDepthMaterial({ side: DoubleSide })
  shadow.onBeforeCompile = (s) => {
    Object.assign(s.uniforms, moved)
    s.vertexShader = s.vertexShader.replace('#include <common>', `#include <common>${PLACE}`).replace('#include <begin_vertex>', `#include <begin_vertex>${MOVE}${LIFT}`)
  }
  return { walls, shadow, night, low, sway }
}
