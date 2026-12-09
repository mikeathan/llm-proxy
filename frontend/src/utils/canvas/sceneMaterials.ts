import { Color, DoubleSide, FrontSide, MeshPhysicalMaterial, MeshStandardMaterial } from 'three'
import type { SceneMaterial, SceneObject, Surfaced } from '../../types/canvas'

// What each material word means to the renderer (ADR-0128): the words are the contract's, the numbers are here. A word is looked up in a
// Map, so no model text ever reaches an object lookup. Glass is opacity, not transmission: transmission renders the scene twice and a phone
// that shares a few WebGL contexts cannot afford it. Glow is an emissive colour with no extra light and no bloom pass.

interface Surface { roughness: number; metalness: number; clearcoat?: number; emissive?: number; opacity?: number }

const SURFACES: ReadonlyMap<SceneMaterial, Surface> = new Map<SceneMaterial, Surface>([
  ['satin', { roughness: 0.5, metalness: 0.05 }],
  ['matte', { roughness: 0.92, metalness: 0 }],
  ['glossy', { roughness: 0.22, metalness: 0.05, clearcoat: 1 }],
  ['metal', { roughness: 0.28, metalness: 1 }],
  ['glass', { roughness: 0.05, metalness: 0.1, opacity: 0.3 }],
  ['glow', { roughness: 0.5, metalness: 0, emissive: 1.1 }],
])

/** A solid at or below this opacity, and any glass or glow, casts no shadow: a shadow as dark as the solid's own would say it is not see-through. */
const CASTS_SHADOW_ABOVE = 0.6

/** The material of one solid and whether it casts and receives shadows. A plane is a surface to stand on or hang a picture on: it receives shadows and casts none. */
export function surfaceOf(o: SceneObject): Surfaced {
  const spec = SURFACES.get(o.material) as Surface
  const color = new Color(o.color)
  const base = { color, roughness: spec.roughness, metalness: spec.metalness, side: o.shape === 'plane' ? DoubleSide : FrontSide }
  const material = spec.clearcoat ? new MeshPhysicalMaterial({ ...base, clearcoat: spec.clearcoat, clearcoatRoughness: 0.08 }) : new MeshStandardMaterial(base)
  if (spec.emissive) {
    material.emissive = color.clone()
    material.emissiveIntensity = spec.emissive
  }
  // Glass is see-through by itself; an opacity the model wrote (below 1) is its own choice.
  const opacity = o.opacity < 1 ? o.opacity : (spec.opacity ?? 1)
  if (opacity < 1) {
    material.transparent = true
    material.opacity = opacity
    material.depthWrite = false
  }
  const lit = o.material !== 'glass' && o.material !== 'glow' && opacity > CASTS_SHADOW_ABOVE && o.shape !== 'plane'
  return { material, castShadow: lit, receiveShadow: true }
}
