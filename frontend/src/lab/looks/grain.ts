import { DataTexture, LinearFilter, LinearMipmapLinearFilter, RedFormat, RepeatWrapping, RGBAFormat } from 'three'
import type { LabPhoto, LabPhotoHeld, LabPhotos } from '../../types/lab'

// The grain of photographs of real things (ambientCG, CC0: photos/SOURCES.md), laid over colours that are worked out: how much lighter or darker each point is
// than its neighbours, and nothing else. The colour, the joints and the size of a surface stay those of the engine and of the scene.

/** Patches wider than this share of the square are dropped: they are what shows that a picture repeats. */
const BROAD = 1 / 16
/** A point stands out from the rest by no more than this many times the usual: one bright speck shows where a picture repeats as a patch does. */
const MOST = 2.5

/** The grain of a grey picture that is given as RGBA: one number a point, 1 on average, that varies by `much`. */
export function grainOf(rgba: Uint8ClampedArray, side: number, much: number): Float32Array {
  const grey = new Float32Array(side * side)
  for (let i = 0; i < grey.length; i++) grey[i] = rgba[i * 4]!
  const reach = Math.max(1, Math.round(side * BROAD))
  // The mean round each point, across the edges too, first along the rows and then down the columns.
  const along = (from: Float32Array, step: (line: number, at: number) => number) => {
    const out = new Float32Array(from.length)
    for (let line = 0; line < side; line++) {
      let sum = 0
      for (let k = -reach; k <= reach; k++) sum += from[step(line, (k + side) % side)]!
      for (let at = 0; at < side; at++) {
        out[step(line, at)] = sum / (2 * reach + 1)
        sum += from[step(line, (at + reach + 1) % side)]! - from[step(line, (at - reach + side) % side)]!
      }
    }
    return out
  }
  const broad = along(along(grey, (y, x) => y * side + x), (x, y) => y * side + x)
  let [sum, squares] = [0, 0]
  for (let i = 0; i < grey.length; i++) { const d = grey[i]! - broad[i]!; grey[i] = d; sum += d; squares += d * d }
  let mean = sum / grey.length
  let wide = Math.sqrt(Math.max(0, squares / grey.length - mean * mean))
  const most = MOST * wide
  ;[sum, squares] = [0, 0]
  for (let i = 0; i < grey.length; i++) { const d = Math.max(mean - most, Math.min(mean + most, grey[i]!)); grey[i] = d; sum += d; squares += d * d }
  mean = sum / grey.length
  wide = Math.sqrt(Math.max(0, squares / grey.length - mean * mean))
  for (let i = 0; i < grey.length; i++) grey[i] = wide > 1e-6 ? 1 + ((grey[i]! - mean) / wide) * much : 1
  return grey
}

let none: DataTexture | undefined
/** The grain of a photograph for a shader: texel times 2 is what to multiply by. It changes nothing where there are no photographs. */
export function grainFor(name: LabPhoto): DataTexture {
  const photos = (globalThis as { labPhotos?: LabPhotos }).labPhotos
  if (photos) return photos.texture(name)
  if (!none) {
    none = new DataTexture(new Uint8Array([128]), 1, 1, RedFormat)
    none.needsUpdate = true
  }
  return none
}

/** What the ground is made of and what walls and roofs are, each in a channel of its own. */
const PACKS = { ground: ['grass', 'gravel', 'stone', 'earth'], wall: ['plaster', 'stone', 'asphalt', 'gravel'] } as const satisfies Record<string, readonly LabPhoto[]>
/** The grain of four materials in one picture, for a shader that has little room for more of them: it reads all four at once, and a texel times 2 is what to
 * multiply by. */
export function packedGrain(pack: keyof typeof PACKS): DataTexture {
  const shared = globalThis as { labPhotos?: LabPhotos; labPacks?: Partial<Record<keyof typeof PACKS, DataTexture>> }
  const packs = (shared.labPacks ??= {})
  const known = packs[pack]
  if (known) return known
  const side = shared.labPhotos?.side ?? 1
  const data = new Uint8Array(side * side * 4).fill(128)
  const texture = repeating(new DataTexture(data, side, side, RGBAFormat))
  PACKS[pack].forEach((name, channel) => shared.labPhotos?.when(name, (grain) => {
    for (let i = 0; i < grain.length; i++) data[4 * i + channel] = byteOf(grain[i]!)
    texture.needsUpdate = true
  }))
  return (packs[pack] = texture)
}

const byteOf = (grain: number) => Math.max(0, Math.min(255, grain * 128))
function repeating(texture: DataTexture): DataTexture {
  texture.wrapS = texture.wrapT = RepeatWrapping
  texture.magFilter = LinearFilter
  texture.minFilter = LinearMipmapLinearFilter
  texture.generateMipmaps = true
  texture.anisotropy = 8
  texture.needsUpdate = true
  return texture
}

/** Keeps the photographs; `read` gives the grain of one when it has it, or never. */
export function photosOf(side: number, read: (name: LabPhoto, done: (grain: Float32Array) => void) => void): LabPhotos {
  const held = new Map<LabPhoto, LabPhotoHeld>()
  const of = (name: LabPhoto): LabPhotoHeld => {
    const known = held.get(name)
    if (known) return known
    // Half grey until it is read, which a shader takes to change nothing.
    const texture = repeating(new DataTexture(new Uint8Array(side * side).fill(128), side, side, RedFormat))
    const one: LabPhotoHeld = { texture, waiting: [] }
    held.set(name, one)
    read(name, (grain) => {
      one.grain = grain
      const data = texture.image.data as Uint8Array
      for (let i = 0; i < data.length; i++) data[i] = byteOf(grain[i]!)
      texture.needsUpdate = true
      for (const use of one.waiting.splice(0)) use(grain)
    })
    return one
  }
  return {
    side,
    texture: (name) => of(name).texture,
    when(name, use) {
      const one = of(name)
      if (one.grain) use(one.grain)
      else one.waiting.push(use)
    },
  }
}
