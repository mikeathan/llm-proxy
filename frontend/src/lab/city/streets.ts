import { grainFor } from '../looks/grain'
import { BufferAttribute, BufferGeometry, type MeshStandardMaterial } from 'three'
import type { CityRoad } from '../../types/lab/city'
import { asidesOf, gridOf } from './shapes'

// What is painted on the ground of a city (ADR-0192): lanes, stop lines and crossings on its streets, slabs on its pavements, and grass with trodden places in
// its parks. A street knows how far the next crossing is, so its lines end where another street comes in.

/** Two ways that go on in nearly the same direction are one street, and do not cross. As the sine of the angle between them. */
const CROSSES = 0.42
/** What of a street is not lined beside the one it meets, in metres. */
const CORNER = 2.5
const FAR = 1e3
/** Only crossings so near are looked at for a part of a street, in metres. */
const NEAR = 250

interface Cut { at: number; half: number }
type Run = readonly [number, number, number, number]

/** Where each street meets others: how far along it, and half the width of the other. */
export function crossingsOf(roads: readonly CityRoad[]): Cut[][] {
  const grid = gridOf<{ road: number; run: Run; from: number }>(60)
  const cuts = roads.map((): Cut[] => [])
  roads.forEach(({ line }, road) => {
    let from = 0
    for (let i = 0; i + 3 < line.length; i += 2) {
      const run = line.slice(i, i + 4) as unknown as Run
      const [ax, az, bx, bz] = run
      const long = Math.hypot(bx - ax, bz - az)
      if (!long) continue
      const met = new Set<{ road: number; run: Run; from: number }>()
      for (let s = 0; s <= Math.ceil(long / 40); s++) { const t = s / Math.ceil(long / 40); for (const o of grid.at(ax + (bx - ax) * t, az + (bz - az) * t)) met.add(o) }
      for (const o of met) {
        if (o.road === road) continue
        const [cx, cz, dx, dz] = o.run
        const other = Math.hypot(dx - cx, dz - cz)
        const turn = (bx - ax) * (dz - cz) - (bz - az) * (dx - cx)
        if (Math.abs(turn) < CROSSES * long * other) continue
        const t = ((cx - ax) * (dz - cz) - (cz - az) * (dx - cx)) / turn
        const u = ((cx - ax) * (bz - az) - (cz - az) * (bx - ax)) / turn
        const [spareT, spareU] = [3 / long, 3 / other]
        if (t < -spareT || t > 1 + spareT || u < -spareU || u > 1 + spareU) continue
        cuts[road]!.push({ at: from + t * long, half: roads[o.road]!.width / 2 })
        cuts[o.road]!.push({ at: o.from + u * other, half: roads[road]!.width / 2 })
      }
      grid.add({ road, run, from }, [Math.min(ax, bx), Math.min(az, bz), Math.max(ax, bx), Math.max(az, bz)])
      from += long
    }
  })
  return cuts.map((list) => list.sort((a, b) => a.at - b.at))
}

/** The streets as ribbons whose points know how far they are from the middle, how far along, how wide the street is and how far the next crossing is. */
export function streetsOf(roads: readonly CityRoad[], y: number): BufferGeometry {
  const [position, lane, index]: [number[], number[], number[]] = [[], [], []]
  const crossings = crossingsOf(roads)
  roads.forEach(({ width, line }, road) => {
    const cuts = crossings[road]!
    const nextTo = (near: readonly Cut[], at: number) => near.reduce((least, c) => Math.min(least, Math.abs(at - c.at) - c.half - CORNER), FAR)
    const w = width / 2
    const aside = asidesOf(line)
    let from = 0
    for (let i = 0; i + 3 < line.length; i += 2) {
      const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
      const long = Math.hypot(bx - ax, bz - az)
      if (!long) continue
      const [ux, uz] = [(bx - ax) / long, (bz - az) / long]
      // How far the next crossing is runs evenly between these places, so the shader may be told at them alone.
      const marks = [0, long]
      const near = cuts.filter((c) => c.at > from - NEAR && c.at < from + long + NEAR)
      for (const c of near) for (const at of [c.at, c.at - c.half - CORNER, c.at + c.half + CORNER]) if (at > from && at < from + long) marks.push(at - from)
      near.forEach((c, k) => { const next = near[k + 1]; const at = next ? (c.at + c.half + next.at - next.half) / 2 - from : 0; if (at > 0 && at < long) marks.push(at) })
      marks.sort((a, b) => a - b)
      marks.forEach((at, k) => {
        // At a bend it ends on the line that it shares with its next part.
        const [jx, jz] = k === 0 ? aside[i / 2]! : k === marks.length - 1 ? aside[i / 2 + 1]! : [-uz, ux]
        const end = k === 0 && !i ? -w / 2 : k === marks.length - 1 && i + 4 >= line.length ? w / 2 : 0
        for (const s of [1, -1]) {
          position.push(ax + ux * (at + end) + jx * w * s, y, az + uz * (at + end) + jz * w * s)
          lane.push(s * w, from + at, width, nextTo(near, from + at))
        }
        const n = position.length / 3
        if (k) index.push(n - 4, n - 2, n - 3, n - 3, n - 2, n - 1)
      })
      from += long
    }
  })
  const g = new BufferGeometry()
  g.setAttribute('position', new BufferAttribute(new Float32Array(position), 3))
  g.setAttribute('normal', new BufferAttribute(new Float32Array(position.length).map((_v, i) => (i % 3 === 1 ? 1 : 0)), 3))
  g.setAttribute('lane', new BufferAttribute(new Float32Array(lane), 4))
  g.setIndex(index)
  return g
}

/** A lane or a way into a yard that is narrower than this, in metres, has nothing painted on it. */
const LINED = 6.5
const STREET = `
  { float across = vLane.x, wide1 = vLane.z, next = vLane.w, px = max(fwidth(vLane.x), fwidth(vLane.y));
    float tar = n2(vGround * 0.22) * 0.5 + n2(vGround * 1.7) * 0.3 + n2(vGround * 11.0) * 0.2;
    // Where the wheels go it is worn pale, and between them it is dark with oil.
    float wheel = 1.0 - smoothstep(0.25, 0.7, abs(abs(abs(across) - wide1 * 0.25) - 0.8));
    diffuseColor.rgb *= 0.72 + 0.5 * tar + 0.10 * wheel;
    diffuseColor.rgb *= 1.0 - 0.16 * smoothstep(0.62, 0.70, n2(vGround * 0.11 + 17.0) + 0.06 * tar);
    float worn = 0.62 + 0.38 * n2(vGround * 3.0), seen = 1.0 - smoothstep(0.6, 2.4, px), line = 0.0;
    float on = smoothstep(4.6, 5.0, next), half1 = 0.075 + px * 0.4;
    line = max(line, on * (1.0 - smoothstep(half1, half1 + px, abs(across))) * (wide1 > 14.0 ? 1.0 : bar(vLane.y / 9.0, 0.0, 0.45, px / 9.0)));
    if (wide1 > 14.0) for (int k = 1; k < 3; k++) line = max(line, on * (1.0 - smoothstep(half1, half1 + px, abs(abs(across) - float(k) * 3.3))) * bar(vLane.y / 9.0, 0.0, 0.4, px / 9.0) * step(float(k) * 3.3 + 1.5, wide1 * 0.5));
    line = max(line, on * 0.7 * (1.0 - smoothstep(half1, half1 + px, abs(abs(across) - wide1 * 0.5 + 0.45))));
    // The bars of a crossing, and the line before which cars wait.
    float zebra = smoothstep(0.4, 0.5, next) * (1.0 - smoothstep(3.3, 3.4, next)) * bar(across / 1.15, 0.0, 0.5, fwidth(across) / 1.15) * step(abs(across), wide1 * 0.5 - 0.5);
    line = max(line, zebra * step(9.0, wide1));
    line = max(line, smoothstep(4.0, 4.1, next) * (1.0 - smoothstep(4.45, 4.6, next)) * step(abs(across), wide1 * 0.5 - 0.5));
    diffuseColor.rgb = mix(diffuseColor.rgb, vec3(0.62, 0.61, 0.57), line * worn * seen * 0.85 * step(LINED, wide1)); }`.replace('LINED', LINED.toFixed(1))
const SLABS = `
  { float px = length(fwidth(vGround)); vec2 slab = vGround / 1.4;
    float tone = h1(floor(slab)) * (1.0 - smoothstep(0.4, 1.4, px));
    float joint = max(bar(slab.x, 0.0, 0.05, fwidth(slab.x)), bar(slab.y, 0.0, 0.05, fwidth(slab.y))) * (1.0 - smoothstep(0.3, 1.0, px));
    diffuseColor.rgb *= (0.80 + 0.16 * tone + 0.24 * n2(vGround * 0.35)) * (1.0 - 0.35 * joint) * (1.0 - 0.25 * smoothstep(0.62, 0.8, n2(vGround * 1.1 + 5.0))); }`
const GRASS = `
  { float broad = n2(vGround * 0.045), fine2 = n2(vGround * 0.6) * 0.6 + n2(vGround * 4.0) * 0.4;
    diffuseColor.rgb = mix(vec3(0.085, 0.125, 0.04), vec3(0.175, 0.19, 0.075), smoothstep(0.3, 0.7, broad * 0.7 + fine2 * 0.3)) * (0.78 + 0.44 * fine2) * diffuse / vec3(0.0908, 0.1413, 0.0423);
    diffuseColor.rgb = mix(diffuseColor.rgb, vec3(0.22, 0.17, 0.11), 0.45 * smoothstep(0.80, 0.92, n2(vGround * 0.11 + 31.0) + 0.1 * fine2)); }`
const GRAVEL = `
  diffuseColor.rgb *= 0.8 + 0.4 * n2(vGround * 2.3) * n2(vGround * 9.0) + 0.1 * n2(vGround * 0.2);`
const SAND = `
  diffuseColor.rgb *= 0.84 + 0.2 * n2(vGround * 0.16) + 0.12 * n2(vGround * 3.1);`
const ROCK = `
  { float beds2 = n2(vGround * 0.09) * 0.5 + n2(vGround * 0.5) * 0.3 + n2(vGround * 2.7) * 0.2; diffuseColor.rgb *= 0.6 + 0.75 * beds2; }`
/** Broken stone, sleepers on it, and two rails worn bright, each only as near as it can be told. */
const RAILS = `
  { float across = vLane.x, px = max(fwidth(vLane.x), fwidth(vLane.y)), near3 = 1.0 - smoothstep(0.15, 0.6, px);
    diffuseColor.rgb *= 0.7 + 0.6 * n2(vGround * 5.0);
    float beam = bar(vLane.y / 0.65, 0.0, 0.4, px / 0.65) * step(abs(across), 1.25);
    diffuseColor.rgb = mix(diffuseColor.rgb, vec3(0.085, 0.07, 0.058), beam * near3);
    float rail1 = 1.0 - smoothstep(0.045, 0.045 + px, abs(abs(across) - 0.72));
    diffuseColor.rgb = mix(diffuseColor.rgb, vec3(0.34, 0.33, 0.32), rail1 * (1.0 - smoothstep(0.5, 1.6, px))); }`
const LOOKS = { street: STREET, pavement: SLABS, park: GRASS, path: GRAVEL, sand: SAND, rock: ROCK, rails: RAILS } as const
/** Whose grain lies on each (looks/grain.ts). */
const GRAIN = { street: 'asphalt', pavement: 'plaster', park: 'grass', path: 'gravel', sand: 'earth', rock: 'stone', rails: 'gravel' } as const

/** Paints a flat part of the city. What else is laid on it, its own `onBeforeCompile`, comes on top. */
export function pave(material: MeshStandardMaterial, look: keyof typeof LOOKS): MeshStandardMaterial {
  const laid = material.onBeforeCompile.bind(material)
  material.onBeforeCompile = (s, gl) => {
    laid(s, gl)
    // The ground's own part brings vGround and the noise with it (ground.ts).
    if (look === 'street' || look === 'rails') {
      s.vertexShader = s.vertexShader.replace('#include <common>', '#include <common>\nattribute vec4 lane; varying vec4 vLane;').replace('#include <begin_vertex>', '#include <begin_vertex>\nvLane = lane;')
      s.fragmentShader = s.fragmentShader.replace('#include <common>', '#include <common>\nvarying vec4 vLane;')
    }
    if (!s.fragmentShader.includes('float h1(')) throw new Error('the ground of a city is painted without its noise')
    s.uniforms.photo = { value: grainFor(GRAIN[look]) }
    s.fragmentShader = s.fragmentShader.replace('#include <common>', '#include <common>\nuniform sampler2D photo;')
      .replace('#include <color_fragment>', `#include <color_fragment>${LOOKS[look]}\n  diffuseColor.rgb *= texture2D(photo, vGround / 4.0).r * 1.992;`)
  }
  material.customProgramCacheKey = () => `lab-${look}`
  return material
}
