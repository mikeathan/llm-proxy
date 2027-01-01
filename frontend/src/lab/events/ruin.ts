import { Box3, BoxGeometry, BufferAttribute, type BufferGeometry, Color, Group, type InstancedMesh, type Light, type Material, Matrix4, Mesh, type MeshStandardMaterial, type Object3D, Quaternion, Vector3 } from 'three'
import type { LabFrameClock, LabRuins, LabSceneShares, LabStage, LabSturdy, LabWaterForce } from '../../types/lab'
import { blazeOf } from './blaze'
import { tumbleOf } from './tumble'
import { cityDust } from '../city/dust'
import { DUST_S } from '../city/collapse'
import { footingOf } from '../field/footing'
import { isSmall } from '../small'
import { fieldOf, wrecksTo } from '../field/field'
import type { LabReactor } from '../../types/lab/field'

// What a flood or a blast does to what a page built itself (ADR-0213): a house of many parts, whether it stands in the world as fixed or is a plain group of
// meshes, comes apart into those parts, which fall, float off and lie where they land. The page writes nothing for it.

/** A thing is taken for a building when it is made of so many parts and is this large, in metres: no rock, tree, post or fence, and no tower or hill. */
const PARTS = 4
const [LOW, HIGH, NARROW, WIDE] = [2, 16, 2, 22]
/** How far its foot may be from the ground, in metres. */
const SUNK = 3
/** Water below this force (depth times speed, in metres) does a house no harm; what is above it adds up until this much has broken one of the plain height. */
const [HARMLESS, BREAKS, PLAIN] = [1, 6, 6]
/** A part longer than this is cut into blocks about this large, in metres, and no part into more, nor all of a house into more. */
const [BLOCK, CUTS, PIECES] = [2, 12, 70]
/** Half the thickness a sheet is given, in metres: one of none would lie in the ground. And the soonest any piece goes, in shares of the time a house takes. */
const [THIN, LEAST_WAIT] = [0.05, 0.02]
const MOST = { full: 500, few: 180 }
/** A house comes apart from the top down over so many seconds: all of it in one picture, it was as if it had been swapped for a heap. */
const PEELS_S = 0.9
/** For so long, in seconds, it raises dust round its foot: until the last of it is down. */
const DUSTS_S = 1.8
/** A swing below this, in metres at 100 m, leaves a house standing; what is above it adds up until this much has brought down one of the plain height. */
const [SWAYS, SHAKEN] = [1, 6]
interface Standing { root: Object3D; centre: Vector3; size: Vector3; harm: number; shaken: { harm: number } }

export function ruinsOf(stage: LabStage): LabRuins {
  const shares = stage.scene.userData as LabSceneShares
  if (shares.ruins) return shares.ruins
  const most = isSmall() ? MOST.few : MOST.full
  const rubble = new Group()
  rubble.userData = { backdrop: true, rubble: true }
  const metre = () => shares.metre ?? shares.land?.metre ?? 1
  const pieces = tumbleOf(stage.scene, metre)
  let standing: Standing[] | null = null
  /** How many things the scene held when its buildings were last looked for. */
  let held = 0
  let gone: { root: Object3D; lights: Light[] }[] = []
  const cut: BufferGeometry[] = []
  /** Materials made for the colours of single copies of an instanced shape. */
  const tinted = new Map<string, Material>()
  /** The foot and the top of the house that is coming apart just now. */
  const tallest = { min: 0, max: 0 }
  const sturdyHarm = new Map<number, number>()
  const shakenHarm = new Map<number, number>()
  /** How many fixed things of the world have come apart into pieces: they keep their share of the room. */
  let taken = 0
  /** The houses that are coming down, and the dust they raise: the cloud is made with the first. */
  let dusty: { house: { index: number; x: number; z: number; width: number; depth: number }; foot: number; age: number; owed: number }[] = []
  let dust: ReturnType<typeof cityDust> | null = null
  const [box, size, centre] = [new Box3(), new Vector3(), new Vector3()]
  const ground = footingOf(stage.scene)

  /** The plain groups of the scene that look like buildings, however deep the page put them. Looked for once, when it first matters. */
  function found(): Standing[] {
    const m = metre()
    const out: Standing[] = []
    stage.scene.updateMatrixWorld(true)
    const look = (root: Object3D) => {
      const own = root.userData
      if (!root.visible || root === rubble || own.backdrop || own.water || own.weather || own.afloat || own.inWorld || own.shadowed) return
      let parts = 0
      root.traverse((o) => { if ((o as Mesh).isMesh) parts++ })
      if (parts < PARTS) return
      box.setFromObject(root)
      box.getSize(size).divideScalar(m)
      box.getCenter(centre)
      const [long, short] = [Math.max(size.x, size.z), Math.min(size.x, size.z)]
      // Too large to be one building: it may be a street or a village put together, so look at what it holds.
      if (size.y > HIGH || long > WIDE) return root.children.forEach(look)
      if (size.y < LOW || short < NARROW || Math.abs(box.min.y - ground(centre.x, centre.z)) > SUNK * m) return
      out.push({ root, centre: centre.clone(), size: size.clone().multiplyScalar(m), harm: 0, shaken: { harm: 0 } })
    }
    stage.scene.children.forEach(look)
    return out
  }

  /** Whether the page still has a thing in the scene. */
  const placed = (o: Object3D): boolean => o.parent === stage.scene || (!!o.parent && placed(o.parent))

  /** The buildings of the page: looked for when it first matters, and again when the scene has been given or has lost something. */
  function houses(): Standing[] {
    const things = stage.scene.children.length
    if (!standing) standing = found()
    else if (things !== held) {
      standing = standing.filter((s) => placed(s.root))
      standing.push(...found().filter((f) => !standing!.some((s) => s.root === f.root)))
    }
    held = things
    return standing
  }

  /** A thing fixed in the world that is of a building's size. */
  const housed = (t: LabSturdy) => t.height >= LOW * metre() * 0.5 && t.height <= HIGH * metre() && Math.max(t.width, t.depth) <= WIDE * metre()
  /** How many pieces one house may come to: all that stand share what there is room for, so that the last to fall leaves rubble too. */
  const share = () => Math.min(PIECES, Math.floor(most / Math.max(1, houses().length + taken + (shares.sturdy?.().filter(housed).length ?? 0))))

  function throwPiece(mesh: Mesh, run: Vector3, push: number) {
    const high = Math.max(0, Math.min(1, (tallest.max - mesh.position.y) / Math.max(1e-6, tallest.max - tallest.min)))
    const m = metre()
    mesh.geometry.computeBoundingBox()
    const half = mesh.geometry.boundingBox!.getSize(new Vector3()).multiply(mesh.scale).multiplyScalar(0.5)
    half.set(Math.max(THIN * m, Math.abs(half.x)), Math.max(THIN * m, Math.abs(half.y)), Math.max(THIN * m, Math.abs(half.z)))
    mesh.castShadow = mesh.receiveShadow = true
    // In the scene from the first piece: a scene where nothing has come down holds only what its page put there.
    if (!rubble.parent) stage.scene.add(rubble)
    rubble.add(mesh)
    const jitter = () => (Math.random() - 0.5) * 2 * m
    // Timber floats off; stone and brick, about one piece in three, stay near where the house stood.
    const timber = pieces.count % 3 !== 0
    const speed = new Vector3(run.x * push + jitter(), Math.random() * 2.5 * m, run.z * push + jitter()).multiplyScalar(timber ? 1 : 0.4)
    const spin = new Vector3(Math.random() - 0.5, Math.random() - 0.5, Math.random() - 0.5).multiplyScalar(5)
    pieces.add(mesh, half, speed, spin, timber, PEELS_S * Math.max(LEAST_WAIT, high) * (0.85 + 0.3 * Math.random()))
  }

  /** One part of a house as it is loose: itself, or blocks of its own size when it is a wall or a roof in one piece. */
  function loosen(part: Mesh, run: Vector3, room: number): number {
    const m = metre()
    const geometry = part.geometry
    geometry.computeBoundingBox()
    const bounds = geometry.boundingBox!
    const scale = part.getWorldScale(new Vector3())
    const turn = part.getWorldQuaternion(new Quaternion())
    const full = bounds.getSize(new Vector3()).multiply(scale)
    const n = [full.x, full.y, full.z].map((v) => Math.max(1, Math.ceil(Math.abs(v) / (BLOCK * m))))
    while (n[0]! * n[1]! * n[2]! > Math.min(CUTS, Math.max(1, room))) n[n.indexOf(Math.max(...n))]!--
    const count = n[0]! * n[1]! * n[2]!
    const run1 = () => 0.45 + Math.random() * 0.4
    if (count === 1) {
      const mesh = new Mesh(geometry, part.material)
      part.getWorldPosition(mesh.position)
      mesh.quaternion.copy(turn)
      mesh.scale.copy(scale)
      throwPiece(mesh, run, run1())
      return 1
    }
    const [wide, tall, deep] = [full.x / n[0]!, full.y / n[1]!, full.z / n[2]!]
    const block = new BoxGeometry(Math.abs(wide) * 0.96, Math.abs(tall) * 0.96, Math.abs(deep) * 0.96)
    cut.push(block)
    // A part painted point by point keeps its paint, as the mean of it: a new block has no points of its own colours.
    const own = geometry.getAttribute('color')
    if (own) {
      const mean = [0, 1, 2].map((c) => { let all = 0; for (let v = 0; v < own.count; v++) all += own.getComponent(v, c); return all / own.count })
      const colours = new Float32Array(block.getAttribute('position')!.count * 3).map((_v, i) => mean[i % 3]!)
      block.setAttribute('color', new BufferAttribute(colours, 3))
    }
    const middle = bounds.getCenter(new Vector3()).multiply(scale)
    for (let i = 0; i < n[0]!; i++) for (let j = 0; j < n[1]!; j++) for (let k = 0; k < n[2]!; k++) {
      const mesh = new Mesh(block, part.material)
      mesh.position.set((i + 0.5) * wide - full.x / 2, (j + 0.5) * tall - full.y / 2, (k + 0.5) * deep - full.z / 2).add(middle).applyQuaternion(turn).add(part.getWorldPosition(new Vector3()))
      mesh.quaternion.copy(turn)
      throwPiece(mesh, run, run1())
    }
    return count
  }

  /** Each copy of an instanced shape as a part of its own, where it stands. */
  function copiesOf(of: InstancedMesh): Mesh[] {
    of.updateWorldMatrix(true, false)
    const m = new Matrix4()
    const colour = new Color()
    /** The shape's material in the colour of one copy of it. */
    const painted = (i: number) => {
      const [material] = [of.material].flat()
      if (!of.instanceColor || !(material as MeshStandardMaterial).color) return of.material
      of.getColorAt(i, colour)
      const key = `${material!.uuid} ${colour.getHex()}`
      let made = tinted.get(key)
      if (!made) {
        made = material!.clone()
        ;(made as MeshStandardMaterial).color.multiply(colour)
        tinted.set(key, made)
      }
      return made
    }
    return Array.from({ length: of.count }, (_v, i) => {
      of.getMatrixAt(i, m)
      const part = new Mesh(of.geometry, painted(i))
      part.applyMatrix4(m.premultiply(of.matrixWorld))
      part.updateMatrixWorld()
      return part
    }).filter((p) => p.scale.lengthSq() > 0)
  }

  /** A house with no room left for a single piece of it stays as it is: it never just vanishes. */
  function wreck(root: Object3D, run: Vector3, allowed: number): boolean {
    const parts: Mesh[] = []
    const lights: Light[] = []
    root.traverse((o) => {
      if ((o as InstancedMesh).isInstancedMesh && o.visible) parts.push(...copiesOf(o as InstancedMesh))
      else if ((o as Mesh).isMesh && o.visible) parts.push(o as Mesh)
      else if ((o as Light).isLight && o.visible) lights.push(o as Light)
    })
    let room = Math.min(allowed, most - pieces.count)
    if (room <= 0 || !parts.length) return false
    // The largest first, each cut no finer than leaves one piece for every part still to come.
    const bulk = (p: Mesh) => { p.geometry.computeBoundingSphere(); return p.geometry.boundingSphere!.radius * Math.max(p.scale.x, p.scale.y, p.scale.z) }
    parts.sort((a, b) => bulk(b) - bulk(a))
    box.setFromObject(root)
    Object.assign(tallest, { min: box.min.y, max: box.max.y })
    box.getSize(size)
    box.getCenter(centre)
    // Only what is of a house's size: a chair that is knocked over raises none.
    if (size.y >= LOW * metre()) dusty.push({ house: { index: gone.length, x: centre.x, z: centre.z, width: size.x, depth: size.z }, foot: box.min.y, age: 0, owed: 0 })
    for (let i = 0; i < parts.length && room > 0; i++) room -= loosen(parts[i]!, run, Math.max(1, room - (parts.length - 1 - i)))
    for (const l of lights) l.visible = false
    root.visible = false
    gone.push({ root, lights })
    return true
  }

  /** Past what there is dust for the houses take turns, as those of a city do. */
  function raise(dt: number) {
    if (!dusty.length) return
    dust ??= cityDust(stage, metre(), { x: 0, y: 0, z: 0 })
    const many = Math.max(1, dusty.length / dust.crowd)
    for (const d of dusty) {
      d.age += dt
      d.owed -= dt
      if (d.owed > 0) continue
      d.owed = DUST_S * many
      dust.at(d.house, Math.min(1, d.age / DUSTS_S), many, d.foot)
    }
    dusty = dusty.filter((d) => d.age < DUSTS_S)
  }

  const run = new Vector3()
  /** A burnt house falls where it stands. */
  const blaze = blazeOf(stage, {
    all: houses,
    others: (x, z, within) => { let at: { x: number; z: number } | null = null; field.without(reactor, () => { at = field.fire(x, z, within) }); return at },
    burning: () => field.burning(),
    fall: (s) => { run.set(0, 0, 0); wreck(s.root, run, share()) },
  })
  /** Ends a fixed thing of the world: built of parts it comes apart into them, else the world breaks it. */
  function fells(t: LabSturdy, allowed: number) {
    if (!t.root || !t.take) t.break()
    else if (wreck(t.root, run, allowed)) { taken++; t.take() }
  }
  /** Adds what the water does to a thing that stands at a place in this look; true when that is the end of it. */
  function wears(force: LabWaterForce, at: { x: number; z: number }, wide: number, deep: number, height: number, so: { harm: number }, seconds: number): boolean {
    const m = metre()
    let worst = { much: 0, runX: 0, runZ: 0 }
    for (const [u, v] of [[wide / 2 + m, 0], [-wide / 2 - m, 0], [0, deep / 2 + m], [0, -deep / 2 - m]] as const) {
      const here = force(at.x + u, at.z + v, m)
      if (here.much > worst.much) worst = here
    }
    so.harm += Math.max(0, worst.much - HARMLESS) * seconds
    run.set(worst.runX, 0, worst.runZ)
    return so.harm > BREAKS * Math.max(1, height / m / PLAIN)
  }

  /** How fast the parts of a thing knocked over by hand fly, in metres a second. */
  const KNOCK = 4
  const ruins: LabRuins = {
    knock(thing, way) {
      return wreck(thing, run.copy(way).setY(0).setLength(KNOCK * metre()), Math.min(PIECES, most - pieces.count))
    },
    flood(force, seconds) {
      shares.sturdy?.().filter(housed).forEach((t: LabSturdy) => {
        const so = { harm: sturdyHarm.get(t.id) ?? 0 }
        if (wears(force, t, t.width, t.depth, t.height, so, seconds)) fells(t, share())
        sturdyHarm.set(t.id, so.harm)
      })
      for (const s of houses()) {
        if (s.root.visible && wears(force, s.centre, s.size.x, s.size.z, s.size.y, s, seconds)) wreck(s.root, run, share())
      }
    },
    shake(metres, seconds) {
      const over = Math.max(0, metres - SWAYS) * seconds
      if (!over) return
      const m = metre()
      // Weak and tall things fail first: the higher of the houses come down sooner, by the chance of where each stands.
      const gives = (so: { harm: number }, at: { x: number; z: number }, height: number) => {
        so.harm += over * Math.min(2, height / m / PLAIN) * (0.5 + Math.abs(Math.sin(at.x * 12.9 + at.z * 78.2)))
        if (so.harm <= SHAKEN) return false
        run.set(Math.sin(at.x), 0, Math.cos(at.z))
        return true
      }
      shares.sturdy?.().filter(housed).forEach((t) => {
        const so = { harm: shakenHarm.get(t.id) ?? 0 }
        if (gives(so, t, t.height)) fells(t, share())
        shakenHarm.set(t.id, so.harm)
      })
      for (const s of houses()) if (s.root.visible && gives(s.shaken, s.centre, s.size.y)) wreck(s.root, run, share())
    },
    blast(x, z, radius, hidden) {
      /** Whether the blast reaches a place; if it does, `run` is how it throws what stands there. */
      const reaches = (at: { x: number; z: number }) => {
        const [dx, dz] = [at.x - x, at.z - z]
        const far = Math.hypot(dx, dz)
        if (far > radius) return false
        const hard = 18 * metre() * (1 - (0.6 * far) / radius)
        run.set((dx / (far || 1)) * hard, 0, (dz / (far || 1)) * hard)
        return true
      }
      const built = houses()
      const sturdy = shares.sturdy?.().filter(housed) ?? []
      // Houses of a page do not hide one another, nor any of them itself.
      const own = new Set<Object3D>([rubble, ...built.map((s) => s.root), ...sturdy.flatMap((t) => (t.root ? [t.root] : []))])
      sturdy.forEach((t) => { if (reaches(t) && !hidden?.(t.x, t.z, undefined, t.height, own)) fells(t, share()) })
      for (const s of built) if (s.root.visible && reaches(s.centre) && !hidden?.(s.centre.x, s.centre.z, s.centre.y - s.size.y / 2, s.size.y, own)) wreck(s.root, run, share())
    },
    reset() {
      for (const { root, lights } of gone) {
        root.visible = true
        for (const l of lights) l.visible = true
      }
      gone = []
      dusty = []
      dust?.reset()
      pieces.clear()
      rubble.clear()
      for (const g of cut.splice(0)) g.dispose()
      for (const made of tinted.values()) made.dispose()
      tinted.clear()
      standing = null
      taken = 0
      blaze.reset()
      sturdyHarm.clear()
      shakenHarm.clear()
    },
  }
  stage.onRestart?.(ruins.reset)
  ;(globalThis as { labClock?: LabFrameClock }).labClock?.beforeRestart(ruins.reset)
  const field = fieldOf(stage)
  const reactor: LabReactor = {
    ignite: blaze.ignite,
    fire: blaze.near,
    burning: blaze.burning,
    react: (cause) => ruins.blast(cause.x, cause.z, wrecksTo(cause), cause.hidden),
    flood: (force, seconds) => ruins.flood(force, seconds),
    dry: () => ruins.reset(),
    shake: (metres, seconds) => ruins.shake(metres, seconds),
  }
  stage.onFrame((dt, time) => { if (dt > 0) { pieces.step(dt, time); raise(dt) }; blaze.step(dt) })
  field.add(reactor)
  shares.ruins = ruins
  return ruins
}
