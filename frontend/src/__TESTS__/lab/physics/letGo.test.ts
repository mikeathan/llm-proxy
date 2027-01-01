import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, Mesh, MeshStandardMaterial } from 'three'
import { RoundedBoxGeometry } from 'three/examples/jsm/geometries/RoundedBoxGeometry.js'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { worldOf } from '../../../lab/physics/world'
import type { LabThing } from '../../../types/lab/physics'
import { labStage } from '../../helpers/labStage'

// What a page builds block by block stands edge to edge, or a little one into the other. A part of it that is let go has to come out: in the owner's dam the released blocks stood
// where they were, gripped by the ones beside them, while the lake ran through them (ADR-0224).

const engine = RAPIER.init().then(() => RAPIER)
beforeAll(async () => { await engine })

describe.each([1, 0.1, 5])('a wall of fixed blocks, at %f units a metre', (metre) => {
  it.each([['edge to edge', 0, false], ['a little one into the other', 0.005, true]] as const)('lets a part that is let go slide out, built %s', async (_name, into, round) => {
    const { stage, run } = labStage()
    const world = worldOf(engine, stage, { metre }, undefined, { reportError: vi.fn() })
    await engine
    await null
    const add = (size: readonly [number, number, number], at: readonly [number, number, number]) => {
      const [w, h, d] = size.map((v) => v * metre) as [number, number, number]
      const mesh = new Mesh(round ? new RoundedBoxGeometry(w, h, d, 2, 0.1 * metre) : new BoxGeometry(w, h, d), new MeshStandardMaterial())
      mesh.position.set(...at).multiplyScalar(metre)
      return world.add(mesh, { fixed: true, material: 'concrete', breaks: false }) as LabThing
    }
    add([400, 10, 400], [0, -5, 0])
    const wide = 30 * (1 + into)
    const blocks = [-2, -1, 0, 1, 2].flatMap((c) => [0, 1].map((k) => ({ c, k, thing: add([30, wide, wide], [0, 15 + 30 * k, 30 * c]) })))
    run(0.3)
    const weight = blocks[0]!.thing.weight
    const loose = blocks.filter((b) => b.c === 0)
    for (const { thing } of loose) { thing.hold(false); thing.kick([14 * metre, 0, 0]) }
    run(4)
    for (const { thing } of loose) expect(thing.position.x / metre).toBeGreaterThan(8)
    expect(loose[0]!.thing.weight / weight).toBeCloseTo(1, 2)
    for (const { thing, c } of blocks) if (c !== 0) expect(Math.abs(thing.position.x)).toBeLessThan(1e-6)
  })
})
