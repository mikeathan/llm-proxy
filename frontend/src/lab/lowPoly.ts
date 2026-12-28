import { BufferGeometry, Color, Float32BufferAttribute, type InstancedMesh, type Material, type Mesh, type Object3D, ShaderMaterial, type Texture, Vector3 } from 'three'

// Any scene of the Lab's stage drawn with few, flat faces (stageView.ts has the switch). The page's own shapes and materials are never touched: what stands in
// for them is put in place for the one picture and taken away again, so the page can go on changing its scene, and normal is exactly what it was.

/** A shape of so few triangles is low already; one with more keeps a few in a hundred of them, and never less than these steps along its longest side. */
const FEW = 40
const COARSER = 7
const FEWEST_STEPS = 3
/** What the page or a tool may change on a material at any time, and the stand-in has to follow. */
const FOLLOWED = ['opacity', 'transparent', 'visible', 'side', 'depthWrite', 'emissiveIntensity', 'metalness', 'wireframe', 'polygonOffset', 'polygonOffsetFactor', 'polygonOffsetUnits'] as const

type Look = Material & { color?: Color; emissive?: Color; map?: Texture | null; flatShading?: boolean }

/** The shape on a coarse grid over its own box, whose corners it keeps: what falls on one point of the grid becomes one point. Null when that gains nothing. */
export function lowered(shape: BufferGeometry): BufferGeometry | null {
  const at = shape.attributes.position
  const names = Object.keys(shape.attributes)
  if (!at || Object.keys(shape.morphAttributes).length || names.some((n) => !['position', 'normal', 'uv', 'color'].includes(n))) return null
  const corners = shape.index?.count ?? at.count
  if (corners / 3 < FEW) return null
  shape.computeBoundingBox()
  const { min, max } = shape.boundingBox!
  const size = max.clone().sub(min)
  const cell = Math.max(size.x, size.y, size.z) / Math.max(FEWEST_STEPS, Math.round(Math.sqrt(corners / 6) / COARSER))
  if (!(cell > 0) || !Number.isFinite(cell)) return null
  const steps = size.toArray().map((s) => (s > 0 ? Math.max(1, Math.round(s / cell)) : 0))
  const p = new Vector3()
  const places = new Map<string, { sum: Vector3; count: number }>()
  const nodeOf = Array.from({ length: at.count }, (_v, i) => {
    p.fromBufferAttribute(at, i)
    const key = p.toArray().map((v, k) => (steps[k] ? Math.round(((v - min.getComponent(k)) / size.getComponent(k)) * steps[k]!) : 0)).join()
    const place = places.get(key) ?? { sum: new Vector3(), count: 0 }
    place.sum.add(p)
    place.count++
    places.set(key, place)
    return key
  })
  for (const { sum, count } of places.values()) sum.divideScalar(count)
  const kept = ['uv', 'color'].filter((n) => shape.attributes[n])
  const out: Record<string, number[]> = { position: [], ...Object.fromEntries(kept.map((n) => [n, []])) }
  const seen = new Set<string>()
  for (let i = 0; i + 2 < corners; i += 3) {
    const three = [0, 1, 2].map((k) => (shape.index ? shape.index.getX(i + k) : i + k))
    const nodes = three.map((v) => nodeOf[v]!)
    if (new Set(nodes).size < 3) continue
    // The same three points in the same turn are one face; the other way round they are the back of a thin thing.
    const first = nodes.indexOf([...nodes].sort()[0]!)
    const key = [0, 1, 2].map((k) => nodes[(first + k) % 3]).join('/')
    if (seen.has(key)) continue
    seen.add(key)
    for (const v of three) {
      out.position!.push(...places.get(nodeOf[v]!)!.sum.toArray())
      for (const n of kept) for (let k = 0; k < shape.attributes[n]!.itemSize; k++) out[n]!.push(shape.attributes[n]!.getComponent(v, k))
    }
  }
  if (seen.size < 4 || seen.size > (corners / 3) * 0.8) return null
  const low = new BufferGeometry()
  for (const [name, list] of Object.entries(out)) low.setAttribute(name, new Float32BufferAttribute(list, name === 'position' ? 3 : shape.attributes[name]!.itemSize))
  low.computeVertexNormals()
  return low
}

/** Draws with the stand-ins. `draw` is the drawing of one picture. */
export function lowPoly() {
  const shapes = new WeakMap<BufferGeometry, { low: BufferGeometry | null; version: number }>()
  const looks = new WeakMap<Material, { low: Look; version: number }>()

  const shapeFor = (shape: BufferGeometry, material: Material | Material[]) => {
    // Several materials go by the order of the triangles, which would be lost.
    if (Array.isArray(material)) return shape
    const version = (shape.attributes.position as { version?: number } | undefined)?.version ?? 0
    const known = shapes.get(shape)
    if (!known) {
      const low = lowered(shape)
      shapes.set(shape, { low, version })
      return low ?? shape
    }
    // One whose points the page moves is left as it is.
    if (known.version !== version && known.low) {
      known.low.dispose()
      known.low = null
    }
    return known.low ?? shape
  }
  const lookFor = (m: Look): Look => {
    let known = looks.get(m)
    if (!known) {
      const low = m.clone() as Look
      Object.assign(low, { flatShading: true, normalMap: null, roughnessMap: null, bumpMap: null })
      if (m.userData.plain) low.map = null
      weathered(m, low)
      known = { low, version: m.version }
      looks.set(m, known)
    }
    const { low } = known
    for (const name of FOLLOWED) if (name in m) Object.assign(low, { [name]: (m as unknown as Record<string, unknown>)[name] })
    if (m.color && low.color) low.color.copy(m.color)
    // The colour of a ready surface is in its picture, which is gone here.
    if (m.userData.plain && low.color) low.color.multiply(m.userData.plain as Color)
    if (m.emissive && low.emissive) low.emissive.copy(m.emissive)
    if (known.version !== m.version) {
      known.version = m.version
      weathered(m, low)
      low.needsUpdate = true
    }
    return low
  }
  /** A shader of the page's own is lost on a stand-in; what the weather lays on a surface goes along (weather.ts). */
  const own = (m: Material) => m instanceof ShaderMaterial || (Object.prototype.hasOwnProperty.call(m, 'onBeforeCompile') && !m.userData.weather) || !('flatShading' in m)
  const weathered = (m: Material, low: Material) => { if (m.userData.weather) Object.assign(low, { onBeforeCompile: m.onBeforeCompile, customProgramCacheKey: m.customProgramCacheKey }) }

  return (scene: Object3D, draw: () => void) => {
    const undo: (() => void)[] = []
    scene.traverseVisible((o) => {
      const mesh = o as Mesh | InstancedMesh
      // Something of the library's that has a low look of its own, such as a city.
      const low = o.userData.low as ((on: boolean) => void) | undefined
      if (low) {
        low(true)
        undo.push(() => low(false))
        return
      }
      if (!mesh.isMesh || !mesh.geometry || [mesh.material].flat().some(own)) return
      const { geometry, material } = mesh
      mesh.geometry = shapeFor(geometry, material)
      mesh.material = Array.isArray(material) ? material.map(lookFor) : lookFor(material)
      undo.push(() => { mesh.geometry = geometry; mesh.material = material })
    })
    try {
      draw()
    } finally {
      for (const back of undo) back()
    }
  }
}
