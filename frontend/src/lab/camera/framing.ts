import { Box3, type InstancedMesh, Matrix4, type Object3D, type PerspectiveCamera, Sphere, Vector3 } from 'three'

// Where the camera of the Lab's stage stands so that a scene fills the picture (ADR-0188). It goes by the points of the shapes, not by a ball round them all: a
// ball round a flat scene, which most are, is mostly empty, and left the scene a quarter of the picture wide.

const MARGIN = 1.06
/** The most points looked at for one shape, and the most copies of an instanced one: enough for its outline. */
const SHAPE_POINTS = 600
const COPIES = 400
const COPY_POINTS = 8

/** Whether an object is part of the setting (a sky, stars, the stage's own helpers) and not of what is framed. */
export const isBackdrop = (o: Object3D) => !!o.userData.backdrop

/** Whether an object is the water's own surface. The scene's `water` is no such mark: under that name it tells its parts where water stands (effects.ts). */
const isWater = (o: Object3D) => o.userData.water === true

/** Points on the outline of what is to be seen, in the world; of what a setting is framed by where there is nothing else. */
export function pointsOf(root: Object3D): Vector3[] {
  // Where nothing but the water stands round an island, it is the island that is looked at.
  const bare = !outlineOf(root, (o) => !isBackdrop(o) && !isWater(o)).length
  const island = bare ? outlineOf(root, (o) => !isWater(o) && (!isBackdrop(o) || !!o.userData.shore)) : []
  if (island.length) return island
  const points = outlineOf(root, (o) => !isBackdrop(o))
  return points.length ? points : outlineOf(root, (o) => !isBackdrop(o) || !!o.userData.frames)
}
/** A water this many times as wide as what stands in it is the setting of those things. */
const WIDE_WATER = 2
const spanOf = (points: Vector3[]) => {
  const size = new Box3().setFromPoints(points).getSize(new Vector3())
  return Math.max(size.x, size.z)
}
/** The points of the things of a scene, for a view or a measure asked for by hand: without a water that is far wider than they are, or those would be specks. */
export function thingsOf(root: Object3D): Vector3[] {
  const all = pointsOf(root)
  const dry = outlineOf(root, (o) => !isBackdrop(o) && !isWater(o))
  return dry.length && spanOf(dry) * WIDE_WATER < spanOf(all) ? dry : all
}
function outlineOf(root: Object3D, counts: (o: Object3D) => boolean): Vector3[] {
  const points: Vector3[] = []
  const place = new Matrix4()
  root.updateWorldMatrix(true, true)
  const visit = (o: Object3D) => {
    if (!o.visible || !counts(o)) return
    const at = (o as { geometry?: InstancedMesh['geometry'] } & Object3D).geometry?.attributes?.position
    if (at) {
      const many = (o as InstancedMesh).isInstancedMesh ? (o as InstancedMesh) : null
      const copies = many ? Math.min(COPIES, many.count) : 1
      const every = Math.max(1, Math.floor(at.count / (many ? COPY_POINTS : SHAPE_POINTS)))
      for (let k = 0; k < copies; k++) {
        if (many) {
          many.getMatrixAt(Math.floor((k * many.count) / copies), place)
          place.premultiply(o.matrixWorld)
        } else place.copy(o.matrixWorld)
        for (let i = 0; i < at.count; i += every) {
          const p = new Vector3(at.getX(i), at.getY(i), at.getZ(i)).applyMatrix4(place)
          if (Number.isFinite(p.x + p.y + p.z)) points.push(p)
        }
      }
    }
    for (const child of o.children) visit(child)
  }
  visit(root)
  return points
}

/** How near the camera sees, by how far off what it looks at is: too near makes surfaces flicker through each other. */
const NEAR_SHARE = 1 / 100
/** Low over the ground (y = 0) it sees nearer, or what lies at one's feet in a street is cut away; but never nearer than a share of the distance. */
const FEET_SHARE = 1 / 2
const NEAREST_SHARE = 1 / 2000
/** In metres: on a land it sees at least so near, or what grows round the camera is cut open while the look is far off. */
const NEAR_METRES = 0.4

/** `metre` is a metre of the land that is shown, where one is. */
export const nearOf = (off: number, height: number, metre = Infinity) =>
  Math.min(off * NEAR_SHARE, Math.max(off * NEAREST_SHARE, Math.min(Math.abs(height) * FEET_SHARE, metre * NEAR_METRES)))

/** The ball round the points, for the light and its shadow; null for a scene with none. */
export function ballOf(points: Vector3[]): { centre: Vector3; radius: number } | null {
  if (!points.length) return null
  const { center, radius } = new Box3().setFromPoints(points).getBoundingSphere(new Sphere())
  return { centre: center, radius: radius || 1 }
}

/** Stands the camera in the direction `from` as near as all the points allow, and gives back what it looks at. */
export function frameCamera(camera: PerspectiveCamera, points: Vector3[], from: Vector3): Vector3 | null {
  if (!points.length) return null
  const back = from.clone().normalize()
  const right = new Vector3(0, 1, 0).cross(back).normalize()
  const up = back.clone().cross(right)
  const tall = Math.tan((camera.fov * Math.PI) / 360) / MARGIN
  const wide = tall * camera.aspect
  let [r, l, t, b] = [-Infinity, -Infinity, -Infinity, -Infinity]
  for (const p of points) {
    const x = p.dot(right), y = p.dot(up), z = p.dot(back)
    r = Math.max(r, x / wide + z)
    l = Math.max(l, -x / wide + z)
    t = Math.max(t, y / tall + z)
    b = Math.max(b, -y / tall + z)
  }
  const depth = new Box3().setFromPoints(points).getCenter(new Vector3()).dot(back)
  const away = Math.max((r + l) / 2, (t + b) / 2, depth + 0.01)
  camera.position.set(0, 0, 0).addScaledVector(right, (wide * (r - l)) / 2).addScaledVector(up, (tall * (t - b)) / 2).addScaledVector(back, away)
  return camera.position.clone().addScaledVector(back, depth - away)
}
