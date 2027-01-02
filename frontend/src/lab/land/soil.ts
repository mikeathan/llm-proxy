import { BufferAttribute, BufferGeometry, Color, Mesh, MeshStandardMaterial, Vector3, Vector4 } from 'three'
import { craterAt } from '../city/ground'
import { noise, noisePicture } from '../looks/noise'
import { packedGrain } from '../looks/grain'
import type { LabNet } from '../../types/lab/hills'
import type { LabClimate, LabCover, LabGrading, LabLandPlan, LabLandUse } from '../../types/lab/land'
import { CLIMATES } from './climates'
import { smooth } from './relief'
import { FRONTS, NET as STREETS, type settleOf } from './settle'
import { LEAST_REACH, MOST_REACH, NARROW, outlineOf } from './outline'
import { USE_GLSL } from './use'

// The ground of the land: one net of points, close together where the scene stands and ever wider apart towards the horizon, and one shader that gives it grass,
// soil, rock, sand and snow by its height and its slope. Its pattern is taken at the size that suits how far off it is seen, so it is as fine at one's feet as
// it is on a far hill.

/** Points along each side: inside the square, and beyond it on each side. A phone does with fewer. */
export const NET = { full: { inside: 145, finer: 193, beyond: 26 }, few: { inside: 73, finer: 145, beyond: 20 } }
/** Sand lies up to a height that is a share of the square: on a great island a much smaller one, or its whole low land was beach. */
const SANDY = 0.35
/** How far the land goes, in sizes. */
export const REACH = 9
/** The town's edge, as the shader takes it. */
function edgeOf(seed: number, mapped: boolean) {
  const { waves, arms } = outlineOf(seed)
  return { edgeLeast: { value: mapped ? 1 : LEAST_REACH }, edgeHigh: { value: new Vector3(...waves.map((w) => w[0])) }, edgeTurn: { value: new Vector3(...waves.map((w) => w[1])) }, armWay: { value: new Vector4(...arms.map((a) => a[0])) }, armLong: { value: new Vector4(...arms.map((a) => a[1])) } }
}
const THROWN = 1.9
/** Where the ground is loose all over, with nothing that holds it. */
const LOOSE: readonly LabClimate[] = ['desert', 'volcanic', 'moon', 'mars']
/** How wide a field is, in metres; on a small land it is a share of that instead. */
const FIELD = { wide: 210, share: 0.17 }
/** How many metres one picture of real ground covers, and from how many metres to a point on it can no longer be told from paint. */
const REAL = { wide: 2.6, from: 0.05, gone: 0.35 }
/** How much of the woods is seen in the colour of the ground, for where the trees end. */
const WOOD = 0.75

const VERTEX = `
attribute vec4 laid; attribute vec4 state; varying vec3 vLand; varying vec3 vUp; varying vec4 vLaid; varying vec4 vState;`
const HELP = `
uniform sampler2D grain; uniform sampler2D grounds; uniform float kept; uniform float fieldWide; uniform vec3 cGrass; uniform vec3 cGrass2; uniform vec3 cSoil; uniform vec3 cRock; uniform vec3 cSand; uniform vec3 cSnow; uniform vec3 cWood; uniform vec3 cTown;
uniform float ripples; uniform float loose; uniform float sandy; uniform float lush; uniform float wide; uniform float scale; uniform float bare; uniform float snowline; uniform float shore; uniform float town; uniform float fields; uniform vec3 edgeHigh; uniform vec3 edgeTurn; uniform vec4 armWay; uniform vec4 armLong; uniform float edgeLeast;
varying vec3 vLand; varying vec3 vUp; varying vec4 vLaid; varying vec4 vState;
uniform float metre; uniform float netSeed; uniform float dry; uniform float dense;
// The same net of streets as in settle.ts.
vec2 onNet(vec2 p) { vec2 a = vec2(p.x * ${Math.cos(STREETS.turn).toFixed(5)} + p.y * ${Math.sin(STREETS.turn).toFixed(5)}, -p.x * ${Math.sin(STREETS.turn).toFixed(5)} + p.y * ${Math.cos(STREETS.turn).toFixed(5)}) / metre; return a + ${STREETS.bend.toFixed(1)} * sin(a.yx / ${STREETS.over.toFixed(1)} + netSeed + vec2(0.0, 1.7)); }
float strip(float x, float every, float half1, float px) { float d = abs(x - floor(x / every + 0.5) * every); return mix(1.0 - smoothstep(half1 - px * 0.5, half1 + px * 0.5 + 0.2, d), 2.0 * half1 / every, smoothstep(0.12, 0.45, px / every)); }
vec4 grainAt(vec2 p, vec2 dx, vec2 dy, float s) { return textureGrad(grain, p * s, dx * s, dy * s); }
// Real ground: grass, gravel, rock and sand, each about 1. It is laid twice, each time moved by as much as a slow noise says, and goes over from one to the other
// where the one or the other is lighter: so no piece of it is seen to come again and no line between two (the variation of textures of Inigo Quilez).
vec4 groundAt(vec2 p, float luck) {
  vec2 dx = dFdx(p), dy = dFdy(p);
  float k = luck * 9.0, i = floor(k), f = fract(k);
  vec4 a = textureGrad(grounds, p + sin(vec2(3.0, 7.0) * i), dx, dy), b = textureGrad(grounds, p + sin(vec2(3.0, 7.0) * (i + 1.0)), dx, dy);
  return mix(a, b, smoothstep(0.2, 0.8, f - 0.3 * dot(a - b, vec4(0.25)))) * 1.992;
}
float dice(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }
// Fields in rows, each with its own crop and a hedge round it: xyz is the colour, w how much of it is seen.
vec4 fieldAt(vec2 p, float px, float some) {
  // Their edges follow the lie of the land, in long bends and in short ones.
  p = mat2(0.88, -0.47, 0.47, 0.88) * p + 0.34 * sin(p.yx * 0.83 + vec2(0.0, 2.1)) + 0.05 * sin(p.yx * 3.9 + vec2(1.3, 0.0));
  float row = floor(p.y * 1.5), wide1 = 0.7 + 0.6 * dice(vec2(row, 5.0));
  p.x = p.x * wide1 + dice(vec2(row, 3.0)) * 7.0;
  vec2 cell = vec2(floor(p.x), row), in1 = vec2(fract(p.x), fract(p.y * 1.5)), size1 = vec2(1.0 / wide1, 0.667);
  vec2 to1 = min(in1, 1.0 - in1) * size1;
  float edge = min(to1.x, to1.y), cut1 = dice(cell + 31.0), at1 = 0.32 + 0.36 * dice(cell + 37.0);
  // Some were parted once more, along or across: no two beside each other are of one size.
  if (cut1 < 0.38) { edge = min(edge, abs(in1.x - at1) * size1.x); cell.x += 0.37 * step(at1, in1.x); }
  else if (cut1 < 0.72) { edge = min(edge, abs(in1.y - at1) * size1.y); cell.y += 0.37 * step(at1, in1.y); }
  float crop = dice(cell), way1 = 3.1416 * dice(cell + 5.0);
  // Most of it is grass and young corn; what is ripe or ploughed stands out because there is little of it.
  vec3 c = crop < 0.34 ? vec3(0.125, 0.165, 0.055) : crop < 0.58 ? vec3(0.165, 0.195, 0.075) : crop < 0.72 ? vec3(0.10, 0.145, 0.045) : crop < 0.84 ? vec3(0.29, 0.245, 0.125) : crop < 0.95 ? vec3(0.165, 0.125, 0.08) : vec3(0.33, 0.30, 0.10);
  // Where the summers are dry the corn is straw and the grass is hay.
  c = mix(c, dot(c, vec3(0.5, 0.45, 0.05)) * vec3(1.62, 1.36, 0.72), dry);
  c *= 0.86 + 0.28 * dice(cell + 9.0);
  c *= 1.0 + (crop < 0.34 ? 0.03 : 0.10) * sin(dot(p, vec2(cos(way1), sin(way1))) * 190.0) * (1.0 - smoothstep(0.004, 0.014, px));
  // A hedge is a few metres wide, and not every field has one.
  c = mix(c, vec3(0.045, 0.07, 0.028), (1.0 - smoothstep(0.009, 0.013 + px, edge)) * (0.25 + 0.6 * step(0.25, dice(cell + 41.0))));
  return vec4(c, step(dice(cell + 21.0), some));
}
${USE_GLSL}
// Crowns of trees seen from above, each in its cell; from far off their shade and light alone.
vec3 canopy(vec2 m, float px, vec3 leaf) {
  // Seen from above only: from near the trees themselves stand there, and crowns painted under them were the scales of a reptile.
  float fade = (1.0 - smoothstep(3.0, 11.0, px)) * smoothstep(0.5, 1.8, px), crown = 1.0;
  if (fade > 0.0) {
    // Each place goes by the crown nearest to it: with one crown to a square the woods were a chequered cloth.
    vec2 c = m / 9.0 + 0.6 * sin(m.yx / 23.0), from = floor(c - 0.5), cell = from;
    float r = 9.0;
    for (int i = 0; i < 4; i++) {
      vec2 k = from + vec2(i & 1, i >> 1);
      float d = distance(c, k + 0.5 + 0.7 * (vec2(dice(k), dice(k + 5.0)) - 0.5));
      if (d < r) { r = d; cell = k; }
    }
    crown = mix(1.0, (0.62 + 0.62 * dice(cell + 2.0)) * (1.02 - 0.5 * min(r, 0.55)), fade);
  }
  return leaf * crown * (1.0 + 0.16 * sin(m.x / 61.0 + 2.0 * sin(m.y / 47.0)) * sin(m.y / 71.0));
}
// Where people live, lot by lot on the net of streets: a roof by its street, a garden with a tree behind it. As many roofs as \`built\` says, as in settle.ts.
vec3 livedAt(vec2 net, float px, float built, float near, vec3 open) {
  float row = floor(net.y / ${STREETS.street.toFixed(1)} + 0.5), off = net.y - row * ${STREETS.street.toFixed(1)};
  vec2 lot = vec2(floor(net.x / ${STREETS.lot.toFixed(1)}), row * 2.0 + step(0.0, off));
  float d1 = dice(lot), d2 = dice(lot + 7.0), d3 = dice(lot + 13.0);
  vec3 garden = mix(mix(vec3(0.075, 0.12, 0.035), vec3(0.19, 0.20, 0.08), d3), open, 0.35);
  float along = (fract(net.x / ${STREETS.lot.toFixed(1)}) - 0.5) * ${STREETS.lot.toFixed(1)};
  // The same sum as the houses' own (frontOf in settle.ts).
  float front = ${(STREETS.off + 1.5).toFixed(1)} + ${FRONTS.toFixed(1)} * (0.5 + 0.5 * sin(floor(net.x / ${STREETS.side.toFixed(1)}) * 1.9 + row * 2.3 + (off < 0.0 ? -0.8 : 0.8)));
  vec2 q = abs(vec2(along - (d2 - 0.5) * 4.0, abs(off) - front)) - vec2(4.0 + 2.5 * d3, 3.4 + d2);
  vec2 block = floor(vec2(net.x / ${STREETS.side.toFixed(1)}, net.y / ${STREETS.street.toFixed(1)} + 0.5));
  float here = max(builtBlock(block, built), near);
  // Seen from near the houses themselves are there: a roof with no house under it lay on the grass like a slab.
  float stands = here * step(d1, 0.88) * smoothstep(0.35, 1.1, px);
  float roof = stands * (1.0 - smoothstep(-px * 0.5, px * 0.5 + 0.1, max(q.x, q.y)));
  vec3 slate = d2 < 0.35 ? vec3(0.30, 0.11, 0.065) : d2 < 0.62 ? vec3(0.085, 0.09, 0.105) : d2 < 0.84 ? vec3(0.36, 0.34, 0.31) : vec3(0.17, 0.10, 0.07);
  float shade = stands * (1.0 - smoothstep(0.0, 1.5, max(q.x - 1.8, q.y - 1.8)));
  vec3 near1 = mix(garden * (1.0 - 0.45 * shade), slate * (0.8 + 0.35 * step(front, abs(off))), roof);
  float tree = 1.0 - smoothstep(2.4, 2.4 + px, length(vec2(along - (d3 - 0.5) * 9.0, abs(off) - 27.0)));
  // Trees too stand there themselves from near, and a dark disc on the grass was no tree's.
  near1 = mix(near1, vec3(0.035, 0.07, 0.025) * (0.8 + 0.6 * d2), tree * step(0.35, d1) * smoothstep(0.35, 1.1, px));
  // From far off a block has one tone, and no two beside each other the same.
  // The denser the place, the less green and the more of pale and red roofs is left of it.
  vec3 roofs = mix(vec3(0.29, 0.17, 0.13), vec3(0.33, 0.32, 0.31), dice(block + 11.0));
  vec3 far1 = mix(mix(vec3(0.09, 0.13, 0.045), vec3(0.17, 0.18, 0.08), dice(block)), roofs, 0.15 + 0.3 * dice(block + 3.0) + 0.35 * smoothstep(0.5, 1.0, built));
  // Single roofs and gardens still catch the eye from some way off.
  far1 *= 1.0 + 0.55 * (dice(floor(net / vec2(26.0, 21.0))) - 0.5) * (1.0 - smoothstep(9.0, 30.0, px));
  return mix(open, mix(near1, far1, smoothstep(2.5, 7.0, px)), here);
}`
const PAINT = `
  vec3 up1 = normalize(vUp);
  vec2 onto = vLand.xz;
  vec2 dx1 = dFdx(onto), dy1 = dFdy(onto);
  // As fine as it is looked at from, down to a few steps away: from nearer than a fiftieth of the land it was one smear.
  float off1 = max(min(0.02 * wide, 1.5 * metre), length(vViewPosition) / scale);
  float lod = log2(off1 * 0.55), step1 = exp2(-floor(lod));
  vec4 fine1 = mix(grainAt(onto, dx1, dy1, step1), grainAt(onto, dx1, dy1, step1 * 0.5), fract(lod));
  vec4 broad = grainAt(onto + 0.21 * wide, dx1, dy1, 0.45 / wide), patch1 = grainAt(onto.yx, dx1.yx, dy1.yx, 2.3 / wide);
  // On a steep face a pattern laid on from above is drawn out into streaks: there it is taken from the two sides it faces, more of the one it faces more.
  // From near, which that is goes by the face that is drawn: where the ground folds, the evened-out slope between its points is another, and whole cliffs were
  // streaks. From farther off, and for the broad pattern, it goes by the evened-out one, or each face stands out.
  float far1 = length(fwidth(vLand.xz / metre));
  vec3 face1 = normalize(mix(abs(normalize(cross(dFdx(vLand), dFdy(vLand)))), abs(up1), smoothstep(0.03, 0.12, far1)));
  float steep1 = smoothstep(0.18, 0.4, 1.0 - face1.y), steep2 = smoothstep(0.18, 0.4, 1.0 - up1.y);
  if (max(steep1, steep2) > 0.0) {
    vec2 from = pow(face1.xz, vec2(4.0));
    float more = from.x / max(1e-4, from.x + from.y), more2 = pow(abs(up1.x), 4.0) / max(1e-4, pow(abs(up1.x), 4.0) + pow(abs(up1.z), 4.0));
    vec2 sa = vLand.zy, sb = vLand.xy;
    vec4 fa = grainAt(sa, dFdx(sa), dFdy(sa), step1), fb = grainAt(sb, dFdx(sb), dFdy(sb), step1);
    vec4 pa = grainAt(sa, dFdx(sa), dFdy(sa), 2.3 / wide), pb = grainAt(sb, dFdx(sb), dFdy(sb), 2.3 / wide);
    fine1 = mix(fine1, mix(fb, fa, more), steep1);
    patch1 = mix(patch1, mix(pb, pa, more2), steep2);
  }
  float slope1 = 1.0 - up1.y, rough1 = fine1.g - 0.5;
  // From near, the ground is the real thing (looks/photos): by it each kind of ground also ends, blade by blade and stone by stone, and not in a soft stain.
  vec2 real = vLand.xz / metre;
  float close1 = 1.0 - smoothstep(${REAL.from.toFixed(2)}, ${REAL.gone.toFixed(2)}, far1);
  vec4 real1 = vec4(1.0);
  if (close1 > 0.0) {
    float luck = textureGrad(grain, real / 90.0, dx1 / metre / 90.0, dy1 / metre / 90.0).g;
    real1 = groundAt(real / ${REAL.wide.toFixed(1)}, luck);
    if (steep1 > 0.0) {
      vec2 from = pow(face1.xz, vec2(4.0));
      real1 = mix(real1, mix(groundAt(vLand.xy / metre / ${REAL.wide.toFixed(1)}, luck), groundAt(vLand.zy / metre / ${REAL.wide.toFixed(1)}, luck), from.x / max(1e-4, from.x + from.y)), steep1);
    }
    real1 = mix(vec4(1.0), real1, close1);
  }
  float high = vLand.y / wide;
  vec3 ground = mix(cGrass, cGrass2, smoothstep(0.36, 0.64, broad.r * 0.6 + patch1.g * 0.4 + rough1 * 0.25));
  // Where little is bare the soil only shows between the grass: laid on whole, each patch was a red stain on a meadow.
  float soil1 = smoothstep(0.78 - bare * 0.5, 0.92 - bare * 0.4, patch1.r + rough1 * 0.6 + 0.3 * (real1.g - real1.r));
  ground = mix(ground, cSoil, soil1 * (1.0 - 0.65 * ripples) * min(1.0, 0.1 + 2.2 * bare) * (0.6 + 0.8 * fine1.r));
  float beach1 = 1.0 - smoothstep(0.010 * sandy, 0.022 * sandy, high - shore);
  // Where the real map covers the place it says what is here; else the sums do.
  vec2 metres = vLand.xz / metre;
  float pxm = length(fwidth(metres));
  float kind = realKind(metres), known = step(-0.5, kind);
  float living = known > 0.5 ? (kind == 4.0 ? 1.0 : kind == 7.0 ? 0.55 : 0.0) : vState.z;
  // In the square of a real city its own houses, streets and gardens stand: none are painted, only the ground between them.
  float mine = kept > 0.0 ? 1.0 - smoothstep(kept * 1.02, kept * 1.06, max(abs(vLand.x), abs(vLand.z))) : 0.0;
  float town1 = mine * smoothstep(0.26, 0.5, vState.z + rough1 * 0.25 + (patch1.g - 0.5) * 0.3);
  living *= 1.0 - mine;
  if (fields > 0.0 && (known < 0.5 || kind == 0.0 || kind == 5.0)) {
    vec2 p = onto / fieldWide;
    vec4 f = fieldAt(p, length(fwidth(p)), fields);
    ground = mix(ground, f.rgb * (0.8 + 0.4 * fine1.g), f.w * (1.0 - smoothstep(0.02, 0.05, slope1)) * (1.0 - smoothstep(0.1, 0.25, vState.y)) * (1.0 - smoothstep(0.02, 0.2, living)));
  }
  // Where the real streets are known, what is round them goes by them (road/field.ts).
  float byMap = step(max(abs(metres.x), abs(metres.y)), streetHalf * 0.995), off3 = offSeen(metres);
  if (living > 0.02 && byMap > 0.5) {
    ground = mix(ground, alongStreet(metres, off3, pxm, living, ground, dry, dense) * (0.86 + 0.28 * fine1.g), smoothstep(0.05, 0.4, living + rough1 * 0.2));
  } else if (living > 0.02 && loose > 0.5) {
    // Trodden earth and gardens, with no net of streets.
    ground = mix(ground, mix(cSoil * 1.15, cGrass2, smoothstep(0.35, 0.75, patch1.g + rough1)), smoothstep(0.05, 0.6, living + rough1 * 0.3) * 0.8 * (1.0 - beach1));
  } else if (living > 0.02) {
    vec2 net = onNet(vLand.xz);
    float px2 = length(fwidth(net)), lived = smoothstep(0.05, 0.4, living + rough1 * 0.2);
    // A village is all of one piece: with its blocks left out here and there its streets were bits that led nowhere.
    float whole1 = step(0.5, vState.w), park1 = max(known, whole1) > 0.5 ? 0.0 : step(parkFrom, parkAt(metres));
    vec2 block = floor(vec2(net.x / ${STREETS.side.toFixed(1)}, net.y / ${STREETS.street.toFixed(1)} + 0.5));
    float full = max(known, smoothstep(0.75, 0.95, living)), one = max(full, whole1), here = max(builtBlock(block, living), one);
    vec3 yard = livedAt(net, px2, living, full, ground);
    yard = mix(yard, mix(vec3(0.105, 0.17, 0.05), canopy(vLand.xz / metre, px2, cWood * 1.2), smoothstep(0.47, 0.53, patch1.b + 0.3 * rough1)), park1);
    float clear1 = 1.0 - smoothstep(2.5, 8.0, px2);
    float paved = max(strip(net.y, ${STREETS.street.toFixed(1)}, 6.0, px2), strip(net.x, ${STREETS.side.toFixed(1)}, 5.6, px2)), way2 = max(strip(net.y, ${STREETS.street.toFixed(1)}, ${STREETS.half.toFixed(1)}, px2), strip(net.x, ${STREETS.side.toFixed(1)}, ${STREETS.half.toFixed(1)}, px2));
    yard = mix(mix(yard, vec3(0.30, 0.29, 0.27), paved * here * (1.0 - park1) * 0.8 * clear1), vec3(0.055, 0.057, 0.06), way2 * here * (1.0 - park1) * (0.35 + 0.65 * clear1));
    ground = mix(ground, yard * (0.86 + 0.28 * fine1.g), lived * (1.0 - beach1));
  }
  ground = mix(ground, cWood * (0.75 + 0.6 * fine1.g), vState.y * ${WOOD.toFixed(2)});
  float wooded1 = known > 0.5 ? float(kind == 2.0) : forestFrom < 8.0 ? smoothstep(-0.03, 0.03, forestAt(metres) - forestFrom) * (1.0 - smoothstep(0.05, 0.3, living)) : 0.0;
  ground = mix(ground, canopy(metres, pxm, cWood * 1.15), wooded1);
  if (kind == 3.0) ground = mix(ground, vec3(0.11, 0.18, 0.055) * (0.85 + 0.3 * fine1.g), 0.85);
  if (kind == 5.0 && fields <= 0.0) ground = mix(ground, vec3(0.22, 0.2, 0.09), 0.6);
  if (kind == 7.0) ground = mix(ground, vec3(0.2, 0.19, 0.18) * (0.72 + 0.56 * patch1.a), 0.7 * (1.0 - mine));
  if (kind == 8.0) ground = cSand * (0.82 + 0.3 * fine1.g);
  if (kind == 9.0) ground = cRock * (0.6 + 0.5 * fine1.r + 0.3 * fine1.g);
  if (kind == 10.0) ground = cSnow;
  ground = mix(ground, mix(cTown, vec3(0.2, 0.19, 0.17), 0.3) * (0.8 + 0.4 * fine1.g), town1);
  if (kind == 6.0) ground = mix(ground, vec3(0.14, 0.14, 0.145), 0.7);
  // Jungle holds on far steeper ground than grass does: only cliffs and the highest slopes of its land are bare.
  float holds = lush * (1.0 - smoothstep(0.2, 0.36, high + (broad.g - 0.5) * 0.12));
  float stony = smoothstep(0.17 + 0.25 * holds, 0.34 + 0.3 * holds, slope1 + rough1 * 0.16 + 0.10 * (real1.b - 1.0) + max(0.0, high - 0.4) * 0.25);
  float crowns = holds * smoothstep(0.014 * sandy, 0.03 * sandy, high - shore + rough1 * 0.012 * sandy) * smoothstep(0.3, 0.55, patch1.r * 0.4 + broad.r * 0.6 + 0.12) * (1.0 - smoothstep(0.02, 0.25, vState.z));
  // Pushed about, or the crowns of a whole hillside stand in rows.
  ground = mix(ground, canopy(mat2(0.82, -0.57, 0.57, 0.82) * metres + (vec2(fine1.b, fine1.a) - 0.5) * 16.0 + (vec2(patch1.g, broad.g) - 0.5) * 30.0, pxm, cWood * 1.25), crowns);
  // From so far that no crown is seen, a wood is still no flat paint: it stands in clumps, darker and lighter.
  float away = smoothstep(3.0, 11.0, pxm);
  ground = mix(ground, canopy(mat2(0.6, 0.8, -0.8, 0.6) * metres / 6.0 + (vec2(broad.g, patch1.b) - 0.5) * 24.0, pxm / 6.0, ground), crowns * away * (1.0 - stony));
  ground *= 1.0 + crowns * away * 0.7 * (patch1.g * 0.6 + broad.b * 0.4 - 0.5);
  // Bare rock lies in beds, which lean and break: a cliff is no one grey.
  // The thin ones cannot be told apart from far off, where they would be stripes.
  float beds = sin(vLand.y / metre * 0.55 + patch1.g * 7.0 + broad.r * 9.0) * 0.5 * (1.0 - smoothstep(1.0, 3.0, pxm)) + sin(vLand.y / metre * 0.13 + broad.b * 11.0) * 0.5;
  // Its face is broken by cracks as fine as the eye is near, here and there and never all round a piece: whole nets of them were the veins of marble.
  float cracks = max(0.0, 1.0 - abs(fine1.g - 0.5) * 11.0) * smoothstep(0.5, 0.66, fine1.b * 0.6 + patch1.a * 0.4);
  ground = mix(ground, cRock * (0.62 + 0.5 * fine1.r + 0.3 * fine1.g) * (1.0 + 0.2 * beds * steep1) * (1.0 - 0.3 * cracks), stony);
  float white = smoothstep(snowline - 0.05, snowline + 0.07, high + (broad.g - 0.5) * 0.12) * (1.0 - smoothstep(0.24, 0.42, slope1 + rough1 * 0.2));
  ground = mix(ground, cSnow, white);
  float beach = 1.0 - smoothstep(0.010 * sandy, 0.022 * sandy, high - shore + rough1 * 0.008 * sandy + 0.002 * (real1.a - 1.0) * sandy);
  ground = mix(ground, cSand, beach * (1.0 - 0.6 * stony));
  ground *= 1.0 - 0.42 * beach * (1.0 - smoothstep(0.0005, 0.005, high - shore));
  // What it is made of, seen from near: grass, and over it soil, rock, and the sand of a shore or a desert.
  ground *= mix(mix(mix(real1.r, real1.g, max(town1, soil1 * min(1.0, 0.1 + 2.2 * bare))), real1.a, max(beach, max(ripples, white))), real1.b, stony);
  // As far as the town goes this way (outline.ts).
  float way = atan(vLand.z, vLand.x + 1e-4);
  float edge = clamp(1.0 + dot(edgeHigh, cos(vec3(2.0, 3.0, 5.0) * way + edgeTurn)), edgeLeast, ${MOST_REACH.toFixed(2)});
  edge = min(${MOST_REACH.toFixed(2)}, edge + dot(armLong, pow(max(cos(way - armWay), 0.0), vec4(${NARROW.toFixed(1)}))));
  float built = 1.0 - smoothstep(town * 0.86, town * 1.12, length(vLand.xz) / edge + (patch1.r - 0.5) * town * 0.9);
  ground = mix(ground, cTown, town > 0.0 ? built : 0.0);
  ground = mix(ground, vLaid.rgb, vLaid.a * smoothstep(0.0, 0.35, vLaid.a + rough1 * 0.5));
  // Small ripples the wind leaves in loose sand, across the way it goes; too fine to be seen far off, and gone there.
  float ripple = sin(dot(metres, vec2(0.93, 0.37)) * 4.5 + patch1.g * 9.0 + broad.r * 14.0);
  ground *= 1.0 + 0.09 * ripples * ripple * (1.0 - smoothstep(0.15, 0.45, pxm)) * (1.0 - steep1) * (1.0 - stony);
  ground *= 0.72 + 0.56 * mix(fine1.g, 0.5, smoothstep(3.0, 9.0, off1 / wide));
  vec3 ash = mix(vec3(0.028, 0.024, 0.021), vec3(0.12, 0.105, 0.09), fine1.r * fine1.g * 1.6);
  // Lightly touched, it is buried in grey-brown dust and broken stuff; only what burnt hard is black.
  ash = mix(mix(vec3(0.085, 0.07, 0.052), vec3(0.2, 0.172, 0.135), fine1.r * fine1.g * 1.6), ash, smoothstep(0.65, 0.95, vState.x));
  ground = mix(ground, ash, 0.95 * smoothstep(0.05, 0.6, vState.x + rough1 * 0.5 * step(0.01, vState.x)));
  // Over all that the land has been made into lies its water, with a pale shore.
  float off2 = known > 0.5 ? (kind == 1.0 ? -12.0 : 1e4) : lakeOff(vLand.xz) / metre;
  ground = mix(ground, vec3(0.24, 0.22, 0.15), 1.0 - smoothstep(4.0, 9.0 + pxm, off2));
  float water1 = 1.0 - smoothstep(-pxm, pxm, off2);
  ground = mix(ground, mix(vec3(0.025, 0.075, 0.10), vec3(0.06, 0.15, 0.17), smoothstep(-30.0, -2.0, off2)), water1);
  if (byMap > 0.5) {
    // The pavement where people live, the verge elsewhere, and the street itself: over the water too, where it is a bridge.
    float street1 = clamp(0.5 - off3 / max(pxm, 0.3), 0.0, 1.0), kerb = clamp(0.5 - (off3 - 1.8) / max(pxm, 0.3), 0.0, 1.0) * (1.0 - smoothstep(3.0, 9.0, pxm));
    ground = mix(ground, mix(vec3(0.15, 0.135, 0.09), vec3(0.29, 0.28, 0.26), max(step(0.3, living), water1)) * (0.85 + 0.3 * fine1.g), kerb * (1.0 - mine) * 0.85);
    ground = mix(ground, vec3(0.062, 0.063, 0.067) * (0.85 + 0.3 * fine1.r), street1 * (1.0 - mine) * 0.94);
    water1 *= 1.0 - street1;
  }
  diffuseColor.rgb = ground;`
const BEND = `#include <normal_fragment_maps>
  normal = normalize(normal + mat3(viewMatrix) * vec3(fine1.b - 0.5, 0.0, fine1.a - 0.5) * (0.75 + 0.8 * stony) * (1.0 - 0.6 * white));`

/** A line of places from side to side: even inside, then each step longer than the last, out to the horizon. */
function linesOf(size: number, inside: number, beyond: number, reach = REACH): number[] {
  const e = size / 2
  const cell = size / (inside - 1)
  // The step grows by the same share each time, so that the last one ends at the reach.
  let [low, high] = [1.01, 3]
  for (let i = 0; i < 40; i++) {
    const q = (low + high) / 2
    if ((cell * q * (q ** beyond - 1)) / (q - 1) < reach * size) low = q; else high = q
  }
  const out: number[] = []
  let at = e
  for (let k = 1; k <= beyond; k++) out.push((at += cell * low ** k))
  return [...out.map((v) => -v).reverse(), ...Array.from({ length: inside }, (_v, i) => i * cell - e), ...out]
}

export function soilOf(plan: LabLandPlan, few: boolean, wooded: (x: number, z: number) => number, settled: ReturnType<typeof settleOf>, use: LabLandUse) {
  const { size, height, level } = plan
  const { inside: usual, finer, beyond: outer } = few ? NET.few : NET.full
  const inside = plan.fine ? finer : usual
  // Real hills need more points to be seen as they are.
  const beyond = plan.map?.rise ? Math.round(outer * 1.7) : outer
  const lines = linesOf(size, inside, beyond, plan.reach)
  const n = lines.length
  const position = new BufferAttribute(new Float32Array(n * n * 3), 3)
  const laid = new BufferAttribute(new Float32Array(n * n * 4), 4)
  const state = new BufferAttribute(new Float32Array(n * n * 4), 4)
  const own = new Color()
  for (let k = 0; k < n; k++) for (let i = 0; i < n; i++) {
    const [v, x, z] = [k * n + i, lines[i]!, lines[k]!]
    position.setXYZ(v, x, height(x, z), z)
    const paint = Math.abs(x) <= size / 2 && Math.abs(z) <= size / 2 ? plan.paint?.(x, z) : null
    if (paint !== null && paint !== undefined) laid.setXYZW(v, own.set(paint).r, own.g, own.b, 1)
  }
  /** Where woods and houses are, for the colour of the ground. */
  function lived(woodedAt: typeof wooded, by: typeof settled) {
    for (let k = 0; k < n; k++) for (let i = 0; i < n; i++) {
      state.setY(k * n + i, woodedAt(lines[i]!, lines[k]!))
      state.setZ(k * n + i, plan.crowded && Math.max(Math.abs(lines[i]!), Math.abs(lines[k]!)) < plan.town * 1.1 ? plan.crowded(lines[i]!, lines[k]!) : by.any && plan.allows(lines[i]!, lines[k]!) ? by.builtAt(lines[i]!, lines[k]!) : 0)
      state.setW(k * n + i, by.wholeAt(lines[i]!, lines[k]!) ? 1 : 0)
    }
    state.needsUpdate = true
  }
  lived(wooded, settled)
  const first = (position.array as Float32Array).slice()
  const index = new Uint32Array((n - 1) * (n - 1) * 6)
  /** Which way each square is cut in two: 1 from its near right corner to its far left one. */
  const cut = new Uint8Array(n * n)
  /** Each is cut along the way its corners differ least in height, so that a crest or a shore that runs across it is drawn as it runs: cut any other way it came out
   * as the teeth of a saw. Where neither is better the cut goes the other way from square to square, or a slope has stripes. */
  function cutAll() {
    for (let k = 0, t = 0; k < n - 1; k++) for (let i = 0; i < n - 1; i++) {
      const p = k * n + i
      const [a, b, c, d] = [position.getY(p), position.getY(p + 1), position.getY(p + n), position.getY(p + n + 1)]
      const [one, other] = [Math.abs(b - c), Math.abs(a - d)]
      cut[p] = Math.abs(one - other) < 1e-3 * (lines[i + 1]! - lines[i]!) ? (i + k) % 2 : one < other ? 1 : 0
      for (const v of cut[p] ? [p, p + n, p + 1, p + 1, p + n, p + n + 1] : [p, p + n, p + n + 1, p, p + n + 1, p + 1]) index[t++] = v
    }
  }
  cutAll()
  const geometry = new BufferGeometry()
  geometry.setAttribute('position', position)
  geometry.setAttribute('laid', laid)
  geometry.setAttribute('state', state)
  geometry.setIndex(new BufferAttribute(index, 1))
  geometry.computeVertexNormals()

  const climate = CLIMATES[plan.climate]
  const colour = (name: 'grass' | 'grass2' | 'soil' | 'rock' | 'sand' | 'snow') => new Color(plan.colors[name] ?? climate[name])
  const wood = climate.leaves.reduce((sum, c) => sum.add(new Color(c)), new Color(0, 0, 0)).multiplyScalar(0.62 / climate.leaves.length)
  const uniforms = {
    grain: { value: noisePicture() }, grounds: { value: packedGrain('ground') }, kept: { value: plan.crowded ? plan.town : 0 }, fieldWide: { value: Math.min(FIELD.wide * plan.metre, FIELD.share * size) }, cGrass: { value: colour('grass') }, cGrass2: { value: colour('grass2') }, cSoil: { value: colour('soil') }, cRock: { value: colour('rock') }, cSand: { value: colour('sand') }, cSnow: { value: colour('snow') },
    ...edgeOf(plan.suburbs?.seed ?? plan.seed, !!plan.suburbs?.mapped),
    ...use.uniforms,
    dry: { value: climate.dry ?? 0 }, dense: { value: plan.suburbs?.dense ?? 0 }, cWood: { value: wood }, cTown: { value: new Color('#6f6d68') }, loose: { value: plan.isle ? 1 : 0 }, sandy: { value: plan.fine ? SANDY : 1 }, lush: { value: plan.wild && level !== null ? (climate.lush ?? 0) : 0 }, wide: { value: size }, ripples: { value: climate.dunes ? 1 : 0 }, scale: { value: plan.scale }, bare: { value: climate.bare }, snowline: { value: plan.snowline ?? climate.snowline }, shore: { value: level === null ? -1e3 : level / size }, town: { value: plan.map ? 0 : plan.town }, fields: { value: plan.fields ?? 0 }, metre: { value: plan.metre }, netSeed: { value: plan.seed },
  }
  const material = new MeshStandardMaterial({ roughness: 0.96, metalness: 0 })
  plan.dress?.(material)
  const before = Object.prototype.hasOwnProperty.call(material, 'onBeforeCompile') ? material.onBeforeCompile.bind(material) : null
  material.onBeforeCompile = (s, gl) => {
    Object.assign(s.uniforms, uniforms)
    s.vertexShader = s.vertexShader.replace('#include <common>', `#include <common>${VERTEX}`).replace('#include <begin_vertex>', '#include <begin_vertex>\nvLand = position; vUp = normal; vLaid = laid; vState = state;')
    // What is laid on the ground comes after its own colour, so the other part is asked first and its text is moved behind this one.
    before?.(s, gl)
    s.fragmentShader = s.fragmentShader.replace('#include <common>', `#include <common>${HELP}`).replace('#include <color_fragment>', `#include <color_fragment>${PAINT}`).replace('#include <normal_fragment_maps>', BEND)
      // Water is smooth and catches the sky; its bed has none of the ground's roughness.
      .replace('#include <roughnessmap_fragment>', '#include <roughnessmap_fragment>\nroughnessFactor = mix(roughnessFactor, 0.08, water1);').replace('normal = normalize(normal + mat3(viewMatrix)', 'normal = normalize(normal + (1.0 - water1) * mat3(viewMatrix)')
  }
  material.customProgramCacheKey = () => `lab-land${before ? '/dressed' : ''}`
  const mesh = new Mesh(geometry, material)
  mesh.frustumCulled = false
  mesh.receiveShadow = true
  mesh.userData = { shadowed: true, backdrop: true, low: () => {} }

  let dug = 0
  /** The line before a place. */
  const before1 = (v: number) => {
    let [a, b] = [0, n - 2]
    while (a < b) { const m = (a + b + 1) >> 1; if (lines[m]! <= v) a = m; else b = m - 1 }
    return a
  }
  const heightAt = (x: number, z: number) => {
    const [i, k] = [before1(x), before1(z)]
    const share = (v: number, a: number) => Math.max(0, Math.min(1, (v - lines[a]!) / (lines[a + 1]! - lines[a]!)))
    const [u, w, p] = [share(x, i), share(z, k), k * n + i]
    const y = (v: number) => position.getY(v)
    // On the very triangle that is drawn, so that what stands there neither floats nor sinks.
    if (cut[p]) return u + w <= 1 ? y(p) + (y(p + 1) - y(p)) * u + (y(p + n) - y(p)) * w : y(p + n + 1) + (y(p + n) - y(p + n + 1)) * (1 - u) + (y(p + 1) - y(p + n + 1)) * (1 - w)
    return u >= w ? y(p) + (y(p + 1) - y(p)) * u + (y(p + n + 1) - y(p + 1)) * w : y(p) + (y(p + n + 1) - y(p + n)) * u + (y(p + n) - y(p)) * w
  }
  /** Calls with each point within a distance of a place, and how far off it is. */
  const near = (x: number, z: number, radius: number, act: (v: number, far: number) => void) => {
    for (let k = before1(z - radius); k <= before1(z + radius) + 1; k++) for (let i = before1(x - radius); i <= before1(x + radius) + 1; i++) {
      const far = Math.hypot(lines[i]! - x, lines[k]! - z)
      if (far <= radius) act(k * n + i, far)
    }
  }
  function burn(x: number, z: number, radius: number, power = 1, open?: (x: number, z: number) => boolean) {
    near(x, z, radius, (v, far) => { if (open?.(position.getX(v), position.getZ(v)) ?? true) state.setX(v, Math.max(state.getX(v), Math.min(1, power * (1 - (far / radius) ** 2) * 1.3))) })
    state.needsUpdate = true
  }
  let graded = 0
  /** Levels the ground in a square round the middle, as people do before they build; under the sea it stays as it is, and so do cliffs and mountains. With `fill`
   * the sea floor is raised there too. */
  function grade({ half, y, blend, most, fill }: LabGrading) {
    // The nearest line past the square is level too, or the ground would begin to rise inside it.
    const edge = lines.find((v) => v >= half) ?? half
    for (let k = 0; k < n; k++) for (let i = 0; i < n; i++) {
      const v = k * n + i
      const [out, now] = [Math.hypot(Math.max(0, Math.abs(lines[i]!) - edge), Math.max(0, Math.abs(lines[k]!) - edge)), position.getY(v)]
      if (out >= blend || (!fill && level !== null && now < level)) continue
      position.setY(v, now + (y - now) * (1 - smooth(0, blend, out)) * (fill ? 1 : 1 - smooth(most, 2 * most, Math.abs(now - y))))
    }
    // It was so before anything happened to it.
    first.set(position.array as Float32Array)
    graded++
    cutAll()
    geometry.index!.needsUpdate = true
    position.needsUpdate = true
    geometry.computeVertexNormals()
  }
  const slopeAt = (x: number, z: number, wideOf = size / 100) => {
    const [dx, dz] = [heightAt(x + wideOf, z) - heightAt(x - wideOf, z), heightAt(x, z + wideOf) - heightAt(x, z - wideOf)]
    return 1 - new Vector3(-dx, 2 * wideOf, -dz).normalize().y
  }
  /** What is painted at a place by the sums of PAINT, each cut in the middle of where one goes over into the next. */
  function cover(x: number, z: number): LabCover {
    const { lush, sandy, shore, snowline } = uniforms
    const high = heightAt(x, z) / size
    if (slopeAt(x, z) > 0.25 + 0.27 * lush.value) return 'rock'
    if (high > snowline.value) return 'snow'
    return LOOSE.includes(plan.climate) || high - shore.value < 0.016 * sandy.value ? 'sand' : 'grass'
  }
  return {
    mesh, heightAt, burn, grade, slopeAt, cover,
    /** The triangles it is drawn with, for what is laid flat on it. */
    net: {
      lines, heightAt,
      cutAt: (i: number, k: number) => cut[k * n + i]!,
      y: (i: number, k: number) => position.getY(k * n + i),
      normal: (i: number, k: number, axis: 0 | 1 | 2) => geometry.attributes.normal!.getComponent(k * n + i, axis),
    } satisfies LabNet,
    /** Paints it as another scale has it. */
    settle(woodedAt: typeof wooded, by: typeof settled, used: LabLandUse, metre: number) {
      lived(woodedAt, by)
      uniforms.metre.value = metre
      uniforms.fieldWide.value = Math.min(FIELD.wide * metre, FIELD.share * size)
      for (const [name, { value }] of Object.entries(used.uniforms)) (uniforms as Record<string, { value: unknown }>)[name]!.value = value
    },
    /** Counts what has changed its height, for those who keep a picture of it. */
    get dug() { return dug + graded },
    /** Digs a hole with a rim; its sides are a little uneven. */
    dig(x: number, z: number, radius: number, depth: number) {
      dug++
      near(x, z, radius * THROWN, (v, far) => {
        const uneven = 1 + 0.18 * noise((position.getX(v) / radius) * 1.9, dug, (position.getZ(v) / radius) * 1.9, 3)
        position.setY(v, position.getY(v) + craterAt((far / radius) * uneven) * depth)
      })
      position.needsUpdate = true
      geometry.computeVertexNormals()
      burn(x, z, radius * 2.4)
    },
    reset() {
      for (let v = 0; v < state.count; v++) state.setX(v, 0)
      state.needsUpdate = true
      if (!dug) return
      dug = 0
      ;(position.array as Float32Array).set(first)
      position.needsUpdate = true
      geometry.computeVertexNormals()
    },
  }
}

/** How thick the woods are at a place, 0 to 1: they stand together and leave glades. */
export const woodsOf = (size: number, seed: number, much: number) => (x: number, z: number) => {
  const at = 0.5 + 0.5 * noise((x / size) * 1.5 + seed * 3.3, 4.5, (z / size) * 1.5, 4)
  return (much && 1) * smooth(0.62 - 0.35 * much, 0.74 - 0.2 * much, at)
}
