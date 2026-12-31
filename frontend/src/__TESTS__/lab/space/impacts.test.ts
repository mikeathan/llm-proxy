import { BoxGeometry, Mesh, MeshStandardMaterial, Scene, SphereGeometry } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { craterOf, impactsOn, impactUniforms, MOST_IMPACTS } from '../../../lab/space/impacts'

function setUp() {
  const scene = new Scene()
  const ball = new Mesh(new SphereGeometry(1, 16, 12), new MeshStandardMaterial())
  ball.scale.setScalar(10)
  scene.add(ball)
  const world = { ball, radius: 10, struck: impactUniforms() }
  const impacts = impactsOn(scene, () => [world])
  const rock = new Mesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial())
  scene.add(rock)
  /** Moves the rock from x to x at so fast, a sixtieth of a second a step. */
  const fly = (from: number, to: number, speed: number) => {
    const step = (speed / 60) * Math.sign(to - from)
    for (let x = from; (to - x) * step > 0; x += step) { rock.position.set(x, 0, 0); impacts.step(1 / 60) }
  }
  const craters = () => world.struck.impacts.value.filter((v) => v.w > 0)
  return { world, rock, impacts, fly, craters }
}

describe('what strikes a world of fx.space', () => {
  it('leaves one crater where it went in, wider the larger and the faster', () => {
    const s = setUp()
    s.fly(20, 5, 8)
    expect(s.craters()).toHaveLength(1)
    expect(s.craters()[0]!.x).toBeCloseTo(1)
    expect(s.world.struck.impactHeat.value[0]).toBeGreaterThan(0.8)
    expect(craterOf(0.1, 4)).toBeGreaterThan(craterOf(0.1, 1))
    expect(craterOf(0.2, 1)).toBeGreaterThan(craterOf(0.1, 1))
  })
  it('leaves none where it only lands, or began inside', () => {
    const gentle = setUp()
    gentle.fly(11, 9, 0.5)
    expect(gentle.craters()).toHaveLength(0)
    const inside = setUp()
    inside.fly(9, 8, 8)
    expect(inside.craters()).toHaveLength(0)
  })
  it('leaves one also where the page takes away what struck as it arrives', () => {
    const s = setUp()
    for (let x = 14; x > -20; x -= 8 / 60) {
      // The page's step comes after the space's own: it moves the rock and, on contact, takes it away.
      s.impacts.step(1 / 60)
      s.rock.position.set(x, 0, 0)
      if (x <= 10.5) { s.rock.removeFromParent(); break }
    }
    s.impacts.step(1 / 60)
    expect(s.craters()).toHaveLength(1)
  })
  it('counts by how fast the two come together, not by how fast both go', () => {
    const carried = setUp()
    for (let i = 0; i < 60; i++) {
      carried.world.ball.position.x = i / 4
      carried.rock.position.set(i / 4 + 10.2, 0, 0)
      carried.impacts.step(1 / 60)
    }
    expect(carried.craters()).toHaveLength(0)
    const run = setUp()
    run.rock.position.set(20, 0, 0)
    for (let x = 0; x < 15; x += 0.1) { run.world.ball.position.x = x; run.impacts.step(1 / 60) }
    expect(run.craters()).toHaveLength(1)
  })
  it('looks at nothing in a scene with no world', () => {
    const scene = new Scene()
    const moved = vi.spyOn(scene, 'updateMatrixWorld')
    impactsOn(scene, () => []).step(1 / 60)
    expect(moved).not.toHaveBeenCalled()
  })
  it('keeps no more than it draws, and none after a restart', () => {
    const s = setUp()
    for (let i = 0; i < MOST_IMPACTS + 3; i++) s.fly(20, 5, 8)
    expect(s.craters()).toHaveLength(MOST_IMPACTS)
    s.impacts.reset()
    expect(s.craters()).toHaveLength(0)
  })
})
