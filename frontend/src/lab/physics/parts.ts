import { type BufferGeometry, Color, type InstancedMesh, type Material, Matrix4, type Mesh, type Object3D, Quaternion, Vector3 } from 'three'
import type { LabLoose, LabPart, LabSolid } from '../../types/lab/physics'

// What of a scene stands for a body of the world (ADR-0193): its place is read from what the page made and written back to it, and its form is read from the
// shape it is drawn with, so that a page says nothing twice.

/** A form is taken for a simple one when its box is that of the parameters it was made with, to this share: a shape that was turned or bent since is not. */
const SAME = 0.02
const NONE = new Matrix4().makeScale(0, 0, 0)
/** So many copies of an instanced mesh are taken as shapes of the group they are in. */
const MOST_COPIES = 500
const COAL = new Color('#14100d')

const alike = (a: Quaternion, b: Quaternion) => Math.abs(a.x - b.x) + Math.abs(a.y - b.y) + Math.abs(a.z - b.z) + Math.abs(a.w - b.w) < 1e-6

type Form = LabSolid['form']
type Sizes = Record<string, number | undefined>
const near = (a: number, b: number) => Math.abs(a - b) <= SAME * Math.max(Math.abs(a), Math.abs(b), 1e-9)

/** The simple form of a shape, whose box is `size` after its scale, or null. */
function formOf(geometry: BufferGeometry, size: Vector3, scale: Vector3): Form {
  const p = ((geometry as { parameters?: Sizes }).parameters ?? {}) as Sizes
  const box = (w = 0, h = 0, d = 0) => near(size.x, w * scale.x) && near(size.y, h * scale.y) && near(size.z, d * scale.z)
  const round = near(scale.x, scale.z)
  switch (geometry.type) {
    case 'BoxGeometry':
    case 'RoundedBoxGeometry':
      return box(p.width, p.height, p.depth) ? { kind: 'box', half: size.clone().multiplyScalar(0.5) } : null
    case 'SphereGeometry':
    case 'IcosahedronGeometry': {
      const wide = 2 * (p.radius ?? 1)
      if (geometry.type === 'IcosahedronGeometry' && (p.detail ?? 0) < 2) return null
      return near(size.x, size.y) && near(size.y, size.z) && Math.abs(size.y - wide * scale.y) < 0.06 * size.y ? { kind: 'ball', radius: (wide / 2) * scale.y } : null
    }
    case 'CylinderGeometry':
    case 'ConeGeometry': {
      const [top, foot, high] = [p.radiusTop ?? 0, p.radiusBottom ?? p.radius ?? 1, p.height ?? 1]
      if (!round || !near(size.y, high * scale.y) || Math.abs(size.x - 2 * Math.max(top, foot) * scale.x) > 0.06 * size.x || (p.thetaLength ?? 7) < 6.28) return null
      if (near(top, foot)) return { kind: 'cylinder', half: size.y / 2, radius: foot * scale.x }
      return top === 0 ? { kind: 'cone', half: size.y / 2, radius: foot * scale.x } : null
    }
    case 'CapsuleGeometry': {
      const [radius, high] = [p.radius ?? 1, p.height ?? 1]
      return round && near(scale.x, scale.y) && near(size.y, (high + 2 * radius) * scale.y) ? { kind: 'capsule', half: (high * scale.y) / 2, radius: radius * scale.x } : null
    }
    default:
      return null
  }
}

/** A shape put into the frame of its body by `place`. */
export function solidOf(geometry: BufferGeometry, place: Matrix4): LabSolid {
  geometry.computeBoundingBox()
  const [at, turn, scale] = [new Vector3(), new Quaternion(), new Vector3()]
  place.decompose(at, turn, scale)
  scale.set(Math.abs(scale.x), Math.abs(scale.y), Math.abs(scale.z))
  const size = geometry.boundingBox!.getSize(new Vector3()).multiply(scale)
  const middle = geometry.boundingBox!.getCenter(new Vector3()).applyMatrix4(place)
  const position = geometry.attributes.position!
  const points = new Float32Array(position.count * 3)
  const v = new Vector3()
  for (let i = 0; i < position.count; i++) v.fromBufferAttribute(position, i).applyMatrix4(place).toArray(points, 3 * i)
  return { points, index: geometry.index ? new Uint32Array(geometry.index.array) : null, form: formOf(geometry, size, scale), at: middle, turn }
}

const drawn = (o: Object3D): o is Mesh => (o as Mesh).isMesh && !!(o as Mesh).geometry?.attributes?.position

/** Blackens the materials of a mesh or a group. Others may be drawn with the same ones, so it gets its own while it is black. */
function charOf(mesh: Object3D) {
  const own = new Map<Mesh, Material | Material[]>()
  let now = 0
  return (share: number) => {
    if (Math.abs(share - now) < 0.02 && share !== 0) return
    now = share
    if (!share) {
      for (const [o, first] of own) { for (const m of [o.material].flat()) m.dispose(); o.material = first }
      own.clear()
      return
    }
    mesh.traverse((o) => {
      if (!drawn(o)) return
      if (!own.has(o)) {
        own.set(o, o.material)
        o.material = Array.isArray(o.material) ? o.material.map((m) => m.clone()) : o.material.clone()
      }
      const first = [own.get(o)!].flat()
      ;[o.material].flat().forEach((m, i) => { const [to, from] = [(m as { color?: Color }).color, (first[i] as { color?: Color }).color]; if (to && from) to.copy(from).lerp(COAL, share) })
    })
  }
}

/** Says whether the page has taken out of its scene what was in it. */
function goneFrom(mesh: Object3D) {
  let stood = false
  return () => {
    let root = mesh
    while (root.parent) root = root.parent
    const here = (root as { isScene?: boolean }).isScene === true
    stood ||= here
    return stood && !here
  }
}

/** A mesh, or a group whose meshes are one thing together. */
export function partOf(mesh: Object3D): LabPart {
  const [m, up, scale] = [new Matrix4(), new Matrix4(), new Vector3()]
  const [spareAt, spareTurn] = [new Vector3(), new Quaternion()]
  const [wasAt, wasTurned] = [mesh.position.clone(), mesh.quaternion.clone()]
  const shown = mesh.visible
  const kept = () => { wasAt.copy(mesh.position); wasTurned.copy(mesh.quaternion) }
  return {
    mesh,
    read(p, q) {
      mesh.updateWorldMatrix(true, false)
      mesh.matrixWorld.decompose(p, q, scale)
      kept()
    },
    write(p, q) {
      const parent = mesh.parent
      if (parent?.parent) {
        // In a group of the page's own that may be moved, turned or scaled.
        parent.updateWorldMatrix(true, false)
        mesh.updateWorldMatrix(false, false)
        mesh.matrixWorld.decompose(spareAt, spareTurn, scale)
        // Its own scale stays as the page set it.
        m.compose(p, q, scale).premultiply(up.copy(parent.matrixWorld).invert()).decompose(mesh.position, mesh.quaternion, spareAt)
      } else {
        mesh.position.copy(p)
        mesh.quaternion.copy(q)
      }
      kept()
    },
    moved: () => mesh.position.distanceToSquared(wasAt) > 1e-14 || !alike(mesh.quaternion, wasTurned),
    gone: goneFrom(mesh),
    show: (on) => { mesh.visible = on && shown },
    solids() {
      mesh.updateWorldMatrix(true, true)
      const [p, q] = [new Vector3(), new Quaternion()]
      mesh.matrixWorld.decompose(p, q, scale)
      const frame = new Matrix4().compose(p, q, new Vector3(1, 1, 1)).invert()
      const found: LabSolid[] = []
      mesh.traverse((o) => {
        if (!drawn(o) || !o.visible || o.userData.unsolid) return
        const place = new Matrix4().multiplyMatrices(frame, o.matrixWorld)
        const copies = o as InstancedMesh
        if (!copies.isInstancedMesh) found.push(solidOf(o.geometry, place))
        else for (let i = 0; i < Math.min(copies.count, MOST_COPIES); i++) {
          copies.getMatrixAt(i, m)
          if (m.determinant()) found.push(solidOf(o.geometry, m.premultiply(place)))
        }
      })
      return found
    },
    look() {
      let found: Mesh | null = null
      mesh.traverse((o) => { if (!found && drawn(o)) found = o })
      return found
    },
    char: charOf(mesh),
  }
}

/** One copy of an instanced mesh. */
export function copyOf(mesh: InstancedMesh, i: number): LabPart {
  const [m, scale, was] = [new Matrix4(), new Vector3(1, 1, 1), new Matrix4()]
  mesh.getMatrixAt(i, was)
  const put = (to: Matrix4) => { mesh.setMatrixAt(i, to); mesh.instanceMatrix.needsUpdate = true }
  const world = () => { mesh.updateWorldMatrix(true, false); mesh.getMatrixAt(i, m); return m.premultiply(mesh.matrixWorld) }
  let hidden = false
  let paint: Color | null = null
  return {
    mesh,
    read(p, q) { world().decompose(p, q, scale); mesh.getMatrixAt(i, was) },
    write(p, q) {
      m.compose(p, q, scale)
      if (mesh.parent?.parent || !mesh.matrixAutoUpdate || mesh.position.lengthSq() || mesh.scale.lengthSq() !== 3 || mesh.quaternion.w !== 1) {
        mesh.updateWorldMatrix(true, false)
        m.premultiply(new Matrix4().copy(mesh.matrixWorld).invert())
      }
      put(m)
      mesh.getMatrixAt(i, was)
    },
    moved() {
      if (hidden) return false
      const [a, b] = [mesh.instanceMatrix.array, was.elements]
      for (const k of [12, 13, 14, 0, 5, 10]) if (Math.abs(a[16 * i + k]! - b[k]!) > 1e-6) return true
      return false
    },
    gone: goneFrom(mesh),
    show(on) {
      if (hidden === !on) return
      hidden = !on
      put(on ? was : NONE)
    },
    solids() {
      const [p, q] = [new Vector3(), new Quaternion()]
      world().decompose(p, q, scale)
      return [solidOf(mesh.geometry, new Matrix4().makeScale(scale.x, scale.y, scale.z))]
    },
    look: () => mesh,
    paint() {
      const material = [mesh.material].flat()[0] as (Material & { color?: Color }) | undefined
      if (!mesh.instanceColor || !material?.color) return null
      const own = material.clone() as Material & { color: Color }
      mesh.getColorAt(i, own.color)
      own.color.multiply(material.color)
      return own
    },
    char(share) {
      if (!share && !paint) return
      if (!paint) {
        // A mesh without colours of its own for its copies has white ones: they are laid over that of its material.
        if (!mesh.instanceColor) for (let k = 0; k < mesh.instanceMatrix.count; k++) mesh.setColorAt(k, new Color(1, 1, 1))
        mesh.getColorAt(i, (paint = new Color()))
      }
      mesh.setColorAt(i, new Color().copy(paint).lerp(COAL, share))
      mesh.instanceColor!.needsUpdate = true
    },
  }
}

const BOX = [-1, 1]
/** A box that another part of the library draws. */
export function looseOf(spec: LabLoose): LabPart {
  const half = spec.size.clone().multiplyScalar(0.5)
  return {
    mesh: null, read: spec.read, write: spec.write, moved: () => false, gone: () => false, look: () => null, char: () => {},
    show: (on) => { if (!on) spec.write(new Vector3(0, -1e6, 0), new Quaternion()) },
    solids: () => [{ points: new Float32Array(BOX.flatMap((x) => BOX.flatMap((y) => BOX.flatMap((z) => [x * half.x, y * half.y, z * half.z])))), index: null, form: { kind: 'box', half }, at: new Vector3(), turn: new Quaternion() }],
  }
}
