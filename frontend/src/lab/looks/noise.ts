import { DataTexture, LinearFilter, LinearMipmapLinearFilter, RepeatWrapping, RGBAFormat, SRGBColorSpace } from 'three'

// Noise for the effects of the Lab's stage: in numbers, for the shapes and textures an experiment works out, and as one small picture that the shaders of
// smoke, water and sky read, which costs a graphics card far less than working it out for every point it draws.

const lattice = (x: number, y: number, z: number) => {
  let h = Math.imul(x, 374761393) ^ Math.imul(y, 668265263) ^ Math.imul(z, 2147483647)
  h = Math.imul(h ^ (h >>> 13), 1274126177)
  return ((h ^ (h >>> 16)) >>> 0) / 4294967295
}
const ease = (t: number) => t * t * (3 - 2 * t)
const mix = (a: number, b: number, t: number) => a + (b - a) * t

const plane = (left: number, right: number, top: number, below: number, k: number, u: number, v: number) =>
  mix(mix(lattice(left, top, k), lattice(right, top, k), u), mix(lattice(left, below, k), lattice(right, below, k), u), v)

/** One octave from 0 to 1. With `wrap` it repeats after that many cells. */
function octave(x: number, y: number, z: number, wrap = 0): number {
  // Asked for millions of times before a scene is seen, so nothing is made here: no lists and no functions (a browser without its optimiser took seconds).
  const i = Math.floor(x)
  const j = Math.floor(y)
  const k = Math.floor(z)
  const u = ease(x - i)
  const v = ease(y - j)
  const w = ease(z - k)
  const left = wrap ? ((i % wrap) + wrap) % wrap : i
  const right = wrap ? (left + 1) % wrap : i + 1
  const top = wrap ? ((j % wrap) + wrap) % wrap : j
  const below = wrap ? (top + 1) % wrap : j + 1
  const near = plane(left, right, top, below, k, u, v)
  return w ? mix(near, plane(left, right, top, below, k + 1, u, v), w) : near
}

function layered(x: number, y: number, z: number, octaves: number, wrap = 0): number {
  let sum = 0
  let size = 1
  let all = 0
  for (let o = 0; o < octaves; o++) {
    const f = 2 ** o
    sum += size * octave(x * f, y * f, z * f + (wrap ? o * 17 : 0), wrap * f)
    all += size
    size /= 2
  }
  return sum / all
}

/** Smooth noise from -1 to 1 with fine detail on it. */
export const noise = (x: number, y = 0, z = 0, octaves = 5) => layered(x, y, z, octaves) * 2 - 1

/** Noise from 0 to 1 over a square that repeats without a seam: `cells` across, another one for each `seed`. */
export const tiled = (u: number, v: number, cells: number, octaves: number, seed: number) => layered(u * cells, v * cells, seed * 101, octaves, cells)

/** Dots along each side of the tile of noise. */
export const NOISE_SIDE = 256
const SIDE = NOISE_SIDE
const CELLS = 8
/** A tile of noise that repeats: a soft one in red, a finer one in green, and the slope of the red one in blue and alpha. */
export function noisePicture(): DataTexture {
  // Made once for all the parts of the library, each of which has this file in it.
  const shared = globalThis as { labGrain?: DataTexture }
  if (shared.labGrain) return shared.labGrain
  const soft = new Float32Array(SIDE * SIDE)
  const data = new Uint8Array(SIDE * SIDE * 4)
  for (let i = 0; i < soft.length; i++) soft[i] = layered(((i % SIDE) / SIDE) * CELLS, (Math.floor(i / SIDE) / SIDE) * CELLS, 0, 5, CELLS)
  const SLOPE = 8
  for (let y = 0; y < SIDE; y++) for (let x = 0; x < SIDE; x++) {
    const at = (a: number, b: number) => soft[((y + b + SIDE) % SIDE) * SIDE + ((x + a + SIDE) % SIDE)]!
    const slope = (d: number) => Math.max(0, Math.min(255, 127.5 + d * SLOPE * 127.5))
    data.set([at(0, 0) * 255, layered((x / SIDE) * CELLS * 2, (y / SIDE) * CELLS * 2, 5, 4, CELLS * 2) * 255, slope(at(1, 0) - at(-1, 0)), slope(at(0, 1) - at(0, -1))], (y * SIDE + x) * 4)
  }
  const picture = new DataTexture(data, SIDE, SIDE, RGBAFormat)
  picture.wrapS = picture.wrapT = RepeatWrapping
  picture.magFilter = LinearFilter
  picture.minFilter = LinearMipmapLinearFilter
  picture.generateMipmaps = true
  // Ground is mostly seen from the side.
  picture.anisotropy = 4
  picture.needsUpdate = true
  shared.labGrain = picture
  return picture
}

type Shade = number | readonly [number, number, number]
/** A picture for a surface, worked out point by point: u and v from 0 to 1, and the same point on a ball of radius 1, for a planet without a seam. */
export function texture(shade: (u: number, v: number, on: { x: number; y: number; z: number }) => Shade, options: { width?: number; height?: number; repeat?: number } = {}): DataTexture {
  const { width = 512, height = 256, repeat = 1 } = options
  const data = new Uint8Array(width * height * 4)
  for (let y = 0; y < height; y++) {
    const v = (y + 0.5) / height
    const down = (1 - v) * Math.PI
    for (let x = 0; x < width; x++) {
      const u = (x + 0.5) / width
      const round = u * 2 * Math.PI
      const c = shade(u, v, { x: -Math.cos(round) * Math.sin(down), y: Math.cos(down), z: Math.sin(round) * Math.sin(down) })
      const [r, g, b] = typeof c === 'number' ? [c, c, c] : c
      data.set([r, g, b].map((n) => Math.max(0, Math.min(255, n * 255))).concat(255), (y * width + x) * 4)
    }
  }
  const made = new DataTexture(data, width, height, RGBAFormat)
  made.colorSpace = SRGBColorSpace
  made.wrapS = made.wrapT = RepeatWrapping
  made.repeat.set(repeat, repeat)
  made.magFilter = LinearFilter
  made.minFilter = LinearMipmapLinearFilter
  made.generateMipmaps = true
  made.anisotropy = 4
  made.needsUpdate = true
  return made
}
