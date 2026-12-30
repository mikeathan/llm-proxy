import type { LabField, LabReactor } from '../../types/lab/field'
import type { LabFrameClock, LabSceneShares, LabStage } from '../../types/lab'

// What happens in a scene (the one engine, ADR-0215): a cause writes here, at a place, and what is there reads it. Kept on the scene and not in this file,
// for every part of the frame's library is built by itself and has its own copy of this code.

/** Within so much of what a harm reached nobody is left, and within so much of it they make off. */
const [GONE, FLEES] = [0.85, 2.2]
/** So many harms are remembered; past that the smallest is forgotten. */
const MOST = 24

export function fieldOf(stage: LabStage, clock = (globalThis as { labClock?: LabFrameClock }).labClock): LabField {
  const shares = stage.scene.userData as LabSceneShares
  if (shares.field) return shares.field
  const reactors: LabReactor[] = []
  let harms: { x: number; z: number; radius: number }[] = []
  let quiet: LabReactor | null = null
  let ids = 0
  const heard = () => reactors.filter((r) => r !== quiet)
  const metre = () => shares.metre ?? shares.land?.metre ?? 1

  function frighten(x: number, z: number, radius: number) {
    if (!(radius > 0) || !Number.isFinite(x + z)) return
    // A front that goes out is told of many times: it is one place.
    const same = harms.find((h) => Math.hypot(h.x - x, h.z - z) < metre())
    if (same) same.radius = Math.max(same.radius, radius)
    else harms = [...harms, { x, z, radius }].sort((a, b) => b.radius - a.radius).slice(0, MOST)
  }

  const field: LabField = {
    add(reactor, early) { if (early) reactors.unshift(reactor); else reactors.push(reactor) },
    strike(given) {
      // With no air there is no wave: what strikes there still throws the ground about.
      const cause = given.wave && shares.vacuum ? { ...given, radius: Math.min(given.radius, given.crater ?? 0) } : given
      if (!(cause.radius > 0) || !Number.isFinite(cause.x + cause.z)) return
      frighten(cause.x, cause.z, cause.radius)
      for (const r of heard()) r.react?.(cause)
    },
    dig(x, z, radius) { heard().some((r) => r.dig?.(x, z, radius)) },
    ignite(x, z) { for (const r of heard()) r.ignite?.(x, z) },
    frighten,
    alarm(x, z) {
      let near: (typeof harms)[number] | null = null
      for (const h of harms) {
        const far = Math.hypot(h.x - x, h.z - z)
        if (far < h.radius * GONE) return { x: h.x, z: h.z, gone: true }
        if (!near && far < h.radius * FLEES) near = h
      }
      return near && { x: near.x, z: near.z, gone: false }
    },
    without(reactor, run) {
      const before = quiet
      quiet = reactor
      try { run() } finally { quiet = before }
    },
    next: () => ++ids,
    clear() { harms = [] },
  }
  stage.onRestart?.(field.clear)
  clock?.beforeRestart(field.clear)
  shares.field = field
  return field
}
