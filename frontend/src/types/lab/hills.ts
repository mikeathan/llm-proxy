import type { BufferGeometry } from 'three'

// A real city on its own hills (ADR-0229): what its parts ask for the height of the ground.

/** The triangles the land is drawn with, which what lies flat on it is cut along: lines from side to side, each square between them cut in two. */
export interface LabNet {
  lines: readonly number[]
  /** Which way a square is cut: 1 from its near right corner to its far left one. */
  cutAt(i: number, k: number): number
  y(i: number, k: number): number
  normal(i: number, k: number, axis: 0 | 1 | 2): number
  /** The height on the very triangle that is drawn. */
  heightAt(x: number, z: number): number
}
/** How high a house stands over the middle of its city, and how far its walls go down below that to the ground on its low side, in metres. */
export interface CityFoot { lift: number; skirt: number }
/** The bridges of a city: how high the way over one lies at a place, or -Infinity, and what they are drawn from. */
export interface CityDecks { at(x: number, z: number): number; shape(groundAt: (x: number, z: number) => number): BufferGeometry | null }
