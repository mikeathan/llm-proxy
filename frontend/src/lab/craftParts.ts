import { BoxGeometry, type BufferGeometry, type ColorRepresentation, CylinderGeometry, Group, Mesh, MeshStandardMaterial, Vector3 } from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'

// What ships and vehicles are put together from. A model of hundreds of parts is drawn as one mesh for each paint (`joined`), so detail costs little.

export const paint = (color: ColorRepresentation, extra: { metalness?: number; roughness?: number } = {}) => new MeshStandardMaterial({ color, roughness: 0.6, ...extra })

export function put(group: Group, geometry: BufferGeometry, material: MeshStandardMaterial, x = 0, y = 0, z = 0): Mesh {
  const mesh = new Mesh(geometry, material)
  mesh.position.set(x, y, z)
  group.add(mesh)
  return mesh
}
/** A box from `bottom` up, its middle at x and z. */
export const block = (group: Group, material: MeshStandardMaterial, [long, tall, wide]: [number, number, number], x: number, bottom: number, z = 0) =>
  put(group, new BoxGeometry(long, tall, wide), material, x, bottom + tall / 2, z)
export const pole = (group: Group, material: MeshStandardMaterial, radius: number, tall: number, x: number, bottom: number, z = 0) =>
  put(group, new CylinderGeometry(radius * 0.8, radius, tall, 10), material, x, bottom + tall / 2, z)
/** A round bar from one place to another: a rail, a stay, a pipe, a jib. */
export function bar(group: Group, material: MeshStandardMaterial, radius: number, from: readonly [number, number, number], to: readonly [number, number, number]): Mesh {
  const [a, b] = [new Vector3(...from), new Vector3(...to)]
  const way = b.clone().sub(a)
  const mesh = put(group, new CylinderGeometry(radius, radius, way.length() || radius, 6), material, ...a.add(b).multiplyScalar(0.5).toArray())
  mesh.quaternion.setFromUnitVectors(new Vector3(0, 1, 0), way.normalize())
  return mesh
}

/** One mesh for each paint, out of all the parts of a group. To a world (physics/parts.ts) only those of the `solid` paints are there: the rails and the
 * stays are one mesh each that reaches all over the model, and as solids would be a block as large as that. */
export function joined(parts: Group, solid: readonly MeshStandardMaterial[]): Group {
  const by = new Map<MeshStandardMaterial, BufferGeometry[]>()
  for (const mesh of parts.children as Mesh[]) {
    mesh.updateMatrix()
    const shape = (mesh.geometry.index ? mesh.geometry.toNonIndexed() : mesh.geometry.clone()).applyMatrix4(mesh.matrix)
    for (const name of Object.keys(shape.attributes)) if (name !== 'position' && name !== 'normal') shape.deleteAttribute(name)
    shape.clearGroups()
    const material = mesh.material as MeshStandardMaterial
    by.set(material, [...(by.get(material) ?? []), shape])
  }
  const group = new Group()
  for (const [material, shapes] of by) {
    const mesh = new Mesh(mergeGeometries(shapes), material)
    mesh.userData.unsolid = !solid.includes(material)
    group.add(mesh)
    for (const shape of shapes) shape.dispose()
  }
  for (const mesh of parts.children as Mesh[]) mesh.geometry.dispose()
  return group
}
