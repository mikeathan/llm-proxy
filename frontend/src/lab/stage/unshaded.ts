import { BackSide, type Material, type Mesh, type Object3D, ShaderMaterial } from 'three'

// The pass that shades where things meet draws every shape once more with one solid material of its own (effects.ts). Where that would not be what is seen, the
// shape is left out of that pass: it is then neither shaded nor shades.

type Drawn = Material & { wireframe?: boolean; alphaMap?: unknown }

const differs = (m: Drawn) => m instanceof ShaderMaterial || m.transparent || !!m.wireframe || m.side === BackSide || m.alphaTest > 0 || !!m.alphaMap
  // A shader changed by the page or the library may move or cut the shape; what the weather lays on it does neither.
  || (Object.prototype.hasOwnProperty.call(m, 'onBeforeCompile') && !m.userData.weather)

export function unshaded(o: Object3D): boolean {
  if (o.userData.backdrop) return true
  const materials = [(o as Mesh).material ?? []].flat() as Drawn[]
  // Open water has nothing to shade, and seen nearly edge on it comes out darker than it is.
  if (o.userData.water) return true
  return materials.some(differs)
}
