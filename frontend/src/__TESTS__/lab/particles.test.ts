import { PerspectiveCamera, Scene, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { particles, widthOf } from '../../lab/particles'
import type { LabFlow, LabStage, LabStep } from '../../types/lab'

vi.mock('../../lab/noise', () => ({ noisePicture: () => null }))

describe('the width of a puff', () => {
  it('grows by its own size over its life, however long that is', () => {
    expect(widthOf(0.3, 1.8, 0)).toBeCloseTo(0.6)
    expect(widthOf(0.3, 1.8, 1)).toBeCloseTo(1.68)
    expect(widthOf(0.3, 0, 1)).toBeCloseTo(0.6)
  })
  it('never turns inside out when it shrinks', () => {
    expect(widthOf(0.3, -2, 1)).toBeGreaterThan(0)
  })
})

describe('puffs in moving air', () => {
  const cloud = (flow?: LabFlow, shares: object = {}) => {
    let move: LabStep = () => {}
    const stage = { scene: new Scene(), camera: new PerspectiveCamera(), sun: null, onFrame: (step: LabStep) => { move = step } } as unknown as LabStage
    Object.assign(stage.scene.userData, shares)
    const puffs = particles(stage, { max: 10, turbulence: 0, flow })
    puffs.emit({ position: [0, 0, 0], life: Infinity })
    for (let t = 0; t < 2; t += 1 / 60) move(1 / 60, t)
    const at = puffs.mesh.geometry.attributes.position!
    return { puffs, move, place: [at.getX(0), at.getY(0), at.getZ(0)] as const }
  }
  it('go where the air goes', () => {
    const [x, y] = cloud(() => [3, 0, 0]).place
    expect(x).toBeGreaterThan(4.5)
    expect(x).toBeLessThan(6)
    expect(y).toBeCloseTo(0)
  })
  it('rise by themselves without it', () => {
    expect(cloud().place[1]).toBeGreaterThan(0.2)
  })
  it('go with the wind of the scene, by its own metre', () => {
    expect(cloud(undefined, { wind: new Vector3(3, 0, 0) }).place[0]).toBeGreaterThan(2)
    expect(cloud(undefined, { wind: new Vector3(3, 0, 0), metre: 0.1 }).place[0]).toBeLessThan(0.6)
  })
  it('fall as fast as all else in the scene, where they fall', () => {
    const fallen = (shares: object) => {
      let move: LabStep = () => {}
      const stage = { scene: new Scene(), camera: new PerspectiveCamera(), sun: null, onFrame: (step: LabStep) => { move = step } } as unknown as LabStage
      Object.assign(stage.scene.userData, shares)
      const sparks = particles(stage, { kind: 'sparks', max: 1 })
      sparks.emit({ position: [0, 0, 0], life: Infinity })
      for (let t = 0; t < 1; t += 1 / 60) move(1 / 60, t)
      return -sparks.mesh.geometry.attributes.position!.getY(0)
    }
    expect(fallen({})).toBeGreaterThan(4)
    expect(fallen({ gravity: 0.98 })).toBeLessThan(0.6)
  })
  it('are let through nothing solid', () => {
    const roof = { outOf: (_x: number, y: number, _z: number, out: Vector3, goes: Vector3) => { goes.set(0, 0, 0); out.set(0, 0.1, 0); return y > 0.1 } }
    expect(cloud(undefined, { world: roof }).place[1]).toBeLessThan(0.11)
  })
  it('are gone after clear', () => {
    const { puffs, move } = cloud()
    puffs.clear()
    move(1 / 60, 3)
    expect(puffs.alive).toBe(0)
  })
  it('are seen in the first picture when the page put them there, and fade in when they come later', () => {
    let move: LabStep = () => {}
    const stage = { scene: new Scene(), camera: new PerspectiveCamera(), sun: null, onFrame: (step: LabStep) => { move = step } } as unknown as LabStage
    const puffs = particles(stage, { max: 10 })
    const seen = (n: number) => puffs.mesh.geometry.attributes.tint!.getW(n)
    puffs.emit({ position: [0, 0, 0], life: 10, opacity: 0.8 })
    move(1 / 60, 0)
    expect(seen(0)).toBeGreaterThan(0.75)
    puffs.emit({ position: [0, 0, 0], life: 10, opacity: 0.8 })
    move(1 / 60, 0)
    expect(Math.min(seen(0), seen(1))).toBeLessThan(0.05)
    puffs.clear()
    puffs.emit({ position: [0, 0, 0], life: 10, opacity: 0.8 })
    move(1 / 60, 0)
    expect(seen(0)).toBeGreaterThan(0.75)
  })
})
