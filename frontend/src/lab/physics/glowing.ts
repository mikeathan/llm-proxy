import { Color, type Material, type Mesh } from 'three'
import type { Thing } from './thing'
import { heatColour, ownColour } from '../looks/heat'

// Things that are hot when they come into the world (ADR-0193): a stone from a crater, a piece of molten metal, an ember. They glow and cool, sooner in water,
// and the pieces of one that breaks have its material, so they go on cooling with it.

const QUENCHED = 12
/** It is at this much of the heat of the brightest at first: a thing in the air is no longer white. */
const HOTTEST = 0.82

type Look = Material & { color?: Color; emissive?: Color; emissiveIntensity?: number }
interface Glowing { thing: Thing; mesh: Mesh; first: Material | Material[]; own: Look[]; left: number; whole: number }

export function glowingOf() {
  let list: Glowing[] = []
  const show = (g: Glowing) => {
    const heat = HOTTEST * (g.left / g.whole) ** 0.7
    const looks = [g.first].flat() as Look[]
    g.own.forEach((m, i) => {
      if (!m.emissive) return
      heatColour(heat, m.emissive)
      m.emissiveIntensity = 1
      if (m.color && looks[i]?.color) m.color.copy(looks[i].color).multiplyScalar(ownColour(heat))
    })
  }
  const giveBack = (g: Glowing) => {
    for (const m of g.own) m.dispose()
    g.mesh.material = g.first
  }
  return {
    add(thing: Thing, seconds: unknown) {
      if (typeof seconds !== 'number' || !(seconds > 0) || !Number.isFinite(seconds)) return
      thing.part.mesh?.traverse((o) => {
        const mesh = o as Mesh
        // The copies of an instanced mesh have one material between them.
        if (!mesh.isMesh || (mesh as { isInstancedMesh?: boolean }).isInstancedMesh) return
        const first = mesh.material
        const own = [first].flat().map((m) => m.clone())
        mesh.material = Array.isArray(first) ? own : own[0]!
        const g = { thing, mesh, first, own, left: seconds, whole: seconds }
        list.push(g)
        show(g)
      })
    },
    step(things: readonly Thing[], dt: number) {
      if (!list.length) return
      const kept = new Set<Thing>()
      for (const t of things) if (!t.gone) { kept.add(t); if (t.origin) kept.add(t.origin) }
      list = list.filter((g) => {
        if (!kept.has(g.thing)) {
          giveBack(g)
          return false
        }
        if (g.left <= 0) return true
        const wet = g.thing.broken ? 0 : g.thing.wet
        g.left = Math.max(0, g.left - dt * (1 + (QUENCHED - 1) * wet))
        show(g)
        return true
      })
    },
    /** As at the opening: what came later is let go. */
    reset() {
      list = list.filter((g) => {
        if (g.thing.later) { giveBack(g); return false }
        g.left = g.whole
        show(g)
        return true
      })
    },
  }
}
