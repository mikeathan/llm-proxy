import { type Mesh, Raycaster, Vector3 } from 'three'

// How high a page's own ground is at a place (cameraFloor.ts), asked at every picture. A ray goes through every triangle: 2 ms for 80,000 on a desktop. So the
// triangles are sorted once into the squares they lie over, and only those of one square are looked at. A ground that changes from one picture to the next is
// searched by the ray, since sorting it anew each time would cost more.

/** Triangles to a square, about. */
const PER_SQUARE = 4
const MOST_SQUARES = 256
const UP = 1000

interface Sorted { points: Float32Array; low: [number, number]; size: [number, number]; side: number; squares: number[][] }

function sort(mesh: Mesh): Sorted {
  const { attributes, index } = mesh.geometry
  const at = attributes.position!
  const count = index ? index.count : at.count
  const points = new Float32Array(count * 3)
  const v = new Vector3()
  let [minX, minZ, maxX, maxZ] = [Infinity, Infinity, -Infinity, -Infinity]
  for (let i = 0; i < count; i++) {
    v.fromBufferAttribute(at, index ? index.getX(i) : i).applyMatrix4(mesh.matrixWorld).toArray(points, i * 3)
    if (v.x < minX) minX = v.x
    if (v.x > maxX) maxX = v.x
    if (v.z < minZ) minZ = v.z
    if (v.z > maxZ) maxZ = v.z
  }
  const side = Math.max(1, Math.min(MOST_SQUARES, Math.round(Math.sqrt(count / 3 / PER_SQUARE))))
  const size: [number, number] = [(maxX - minX || 1) / side, (maxZ - minZ || 1) / side]
  const squares: number[][] = Array.from({ length: side * side }, () => [])
  const cell = (value: number, low: number, wide: number) => Math.max(0, Math.min(side - 1, Math.floor((value - low) / wide)))
  for (let t = 0; t + 9 <= points.length; t += 9) {
    const [x0, x1, x2, z0, z1, z2] = [points[t]!, points[t + 3]!, points[t + 6]!, points[t + 2]!, points[t + 5]!, points[t + 8]!]
    for (let k = cell(Math.min(z0, z1, z2), minZ, size[1]); k <= cell(Math.max(z0, z1, z2), minZ, size[1]); k++) {
      for (let i = cell(Math.min(x0, x1, x2), minX, size[0]); i <= cell(Math.max(x0, x1, x2), minX, size[0]); i++) squares[k * side + i]!.push(t)
    }
  }
  return { points, low: [minX, minZ], size, side, squares }
}

/** The highest of the triangles over a place; null where none is. */
function highest({ points: p, low, size, side, squares }: Sorted, x: number, z: number): number | null {
  const [i, k] = [Math.floor((x - low[0]) / size[0]), Math.floor((z - low[1]) / size[1])]
  let top: number | null = null
  for (const t of squares[Math.min(k, side - 1) * side + Math.min(i, side - 1)] ?? []) {
    const [ax, az, bx, bz] = [p[t]!, p[t + 2]!, p[t + 3]! - p[t]!, p[t + 5]! - p[t + 2]!]
    const [cx, cz] = [p[t + 6]! - ax, p[t + 8]! - az]
    const area = bx * cz - cx * bz
    if (!area) continue
    const [u, v] = [((x - ax) * cz - cx * (z - az)) / area, (bx * (z - az) - (x - ax) * bz) / area]
    if (u < -1e-6 || v < -1e-6 || u + v > 1 + 1e-6) continue
    const y = p[t + 1]! + u * (p[t + 4]! - p[t + 1]!) + v * (p[t + 7]! - p[t + 1]!)
    if (top === null || y > top) top = y
  }
  return i < 0 || k < 0 || i > side || k > side ? null : top
}

/** Gives the top of a mesh at a place, or null. */
export function topsOf(): (mesh: Mesh, x: number, z: number) => number | null {
  const ray = new Raycaster()
  const down = new Vector3(0, -1, 0)
  let seen = ''
  let sorted: Sorted | null = null
  const byRay = (mesh: Mesh, x: number, z: number) => {
    mesh.geometry.computeBoundingBox()
    ray.set(new Vector3(x, mesh.geometry.boundingBox!.clone().applyMatrix4(mesh.matrixWorld).max.y + UP, z), down)
    return ray.intersectObject(mesh, false)[0]?.point.y ?? null
  }
  return (mesh, x, z) => {
    const { position } = mesh.geometry.attributes
    // Copies, bones and shapes that blend are not where the points say.
    const special = mesh as { isInstancedMesh?: boolean; isSkinnedMesh?: boolean }
    if (special.isInstancedMesh || special.isSkinnedMesh || mesh.geometry.morphAttributes.position) return byRay(mesh, x, z)
    const now = `${mesh.geometry.uuid} ${(position as { version?: number }).version} ${mesh.geometry.index?.version} ${mesh.matrixWorld.elements.join()}`
    if (now !== seen) {
      seen = now
      sorted = null
      return byRay(mesh, x, z)
    }
    sorted ??= sort(mesh)
    return highest(sorted, x, z)
  }
}
