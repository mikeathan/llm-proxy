import { BoxGeometry, Group, InstancedMesh, Matrix4, Mesh, MeshBasicMaterial, PerspectiveCamera, PlaneGeometry, Scene, Vector2 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { touchOf } from '../../lab/touch'
import type { LabSceneShares, LabStage, LabStep } from '../../types/lab'

/** A camera 10 units back that looks at 0, 1, 0: the middle of the picture is that place. */
function made() {
  const scene = new Scene()
  const camera = new PerspectiveCamera(45, 1, 0.1, 100)
  camera.position.set(0, 1, 10)
  camera.lookAt(0, 1, 0)
  const steps: LabStep[] = []
  const stage = { scene, camera, onFrame: (s: LabStep) => { steps.push(s) } } as unknown as LabStage
  const shares = scene.userData as LabSceneShares
  return { scene, shares, touch: touchOf(stage) }
}
const box = (x = 0, y = 0, z = 0, size = 2) => {
  const mesh = new Mesh(new BoxGeometry(size, size, size), new MeshBasicMaterial())
  mesh.position.set(x, y + 1, z)
  return mesh
}
const middle = new Vector2()

describe('a tap on a scene', () => {
  it('says so where there is nothing', () => {
    expect(made().touch('push', middle)).toEqual({ done: false, words: 'Nothing there' })
  })

  it('pushes a thing of the world away from the one who looks', () => {
    const { shares, touch } = made()
    const kick = vi.fn()
    const thing = { fixed: false, kick }
    const [smash, light] = [vi.fn(() => true), vi.fn(() => false)]
    shares.world = { look: () => ({ thing, away: 9 }), smash, light } as unknown as LabSceneShares['world']
    expect(touch('push', middle).done).toBe(true)
    const [speed] = kick.mock.calls[0]!
    expect([speed.z < 0, speed.y > 0]).toEqual([true, true])
    expect(touch('break', middle)).toEqual({ done: true, words: 'Broken' })
    // Only what did happen is said: stone does not burn.
    expect(touch('burn', middle)).toEqual({ done: false, words: 'That does not burn' })
    expect([smash.mock.calls.length, light.mock.calls.length]).toEqual([1, 1])
  })

  it('breaks what a page built into its parts, copies of one shape too', () => {
    const { scene, touch } = made()
    const house = new Group()
    const planks = new InstancedMesh(new BoxGeometry(0.5, 0.1, 0.5), new MeshBasicMaterial(), 3)
    for (let i = 0; i < 3; i++) planks.setMatrixAt(i, new Matrix4().makeTranslation(i - 1, 2.2, 0))
    house.add(box(), planks)
    scene.add(house)
    expect(touch('break', middle).done).toBe(true)
    expect(house.visible).toBe(false)
    const rubble = scene.children.find((o) => o !== house && o.userData.backdrop)!
    expect(rubble.children.length).toBeGreaterThanOrEqual(4)
    expect(touch('break', middle).done).toBe(false)
  })

  it('takes what is nearest, and leaves the ground of a page whole', () => {
    const { scene, touch } = made()
    const ground = new Mesh(new PlaneGeometry(200, 200), new MeshBasicMaterial())
    ground.position.z = -20
    const near = box(0, 0, 2)
    scene.add(ground, near)
    touch('break', middle)
    expect([near.visible, ground.visible]).toEqual([false, true])
    expect(touch('break', middle).done).toBe(false)
    expect(ground.visible).toBe(true)
  })

  it('goes through what is there only to be framed and is not drawn', () => {
    const { scene, touch } = made()
    const frame = box(0, 0, 3, 4)
    frame.material = new MeshBasicMaterial({ colorWrite: false, depthWrite: false })
    scene.add(frame, box())
    expect(touch('push', middle).words).toBe('That cannot be pushed: try Break')
    expect(touch('break', middle).done).toBe(true)
    expect(frame.visible).toBe(true)
  })

  it('does not move or light what only stands there, and says why', () => {
    const { scene, touch } = made()
    scene.add(box())
    expect(touch('push', middle)).toEqual({ done: false, words: 'That cannot be pushed: try Break' })
    expect(touch('burn', middle).done).toBe(false)
  })

  it('makes water splash, and does not burn it', () => {
    const { scene, shares, touch } = made()
    const water = new Mesh(new PlaneGeometry(20, 20), new MeshBasicMaterial())
    water.userData = { water: true, backdrop: true }
    scene.add(water)
    shares.splash = vi.fn()
    expect(touch('push', middle).done).toBe(true)
    expect(shares.splash).toHaveBeenCalledOnce()
    expect(touch('burn', middle).done).toBe(false)
  })

  it('lights the land where it is tapped, leaves bare ground as it is, and fells what grows there', () => {
    const { scene, shares, touch } = made()
    const ground = new Mesh(new PlaneGeometry(200, 200), new MeshBasicMaterial())
    ground.userData.backdrop = true
    scene.add(ground)
    const [ignite, fell] = [vi.fn(), vi.fn()]
    shares.land = { size: 90, metre: 1, heightAt: (_x: number, z: number) => (z <= 0 ? 1.5 : 0), ignite, fell } as unknown as LabSceneShares['land']
    expect(touch('burn', middle).done).toBe(true)
    expect(ignite.mock.calls[0]![1]).toBeCloseTo(0, 0)
    expect(touch('break', middle).done).toBe(false)
    ignite.mockReturnValue(false)
    expect(touch('burn', middle)).toEqual({ done: false, words: 'Nothing there to burn' })
    const trees = new InstancedMesh(new BoxGeometry(2, 2, 2), new MeshBasicMaterial(), 1)
    trees.setMatrixAt(0, new Matrix4().makeTranslation(0, 1, 0))
    trees.userData = { backdrop: true, grows: true }
    trees.raycast = () => {}
    scene.add(trees)
    expect(touch('break', middle).done).toBe(true)
    expect(fell).toHaveBeenCalledOnce()
  })

  it('breaks a house of a city, also from kilometres off', () => {
    const { scene, shares, touch } = made()
    scene.children.length = 0
    const tap = vi.fn(() => true)
    shares.city = { topAt: (_x: number, z: number) => (z < -5000 ? 100 : -100), tap, reset: vi.fn() } as unknown as LabSceneShares['city']
    expect(touch('break', middle).done).toBe(true)
    expect(tap).toHaveBeenCalledWith(0, expect.closeTo(-5001, -1), false)
    expect(touch('push', middle).done).toBe(false)
  })
})
