import type { LabLiquidKind, LabLiquidLook } from '../../types/lab/liquid'

// The thick liquids a page may name. Any other is one of these with a colour of its own: chocolate is honey, tar is oil.

export const KINDS: Readonly<Record<LabLiquidKind, LabLiquidLook>> = {
  lava: { dense: 2600, speed: 1, stands: 0.1, cools: 26, color: '#26211e', roughness: 0.9, opacity: 1 },
  metal: { dense: 7200, speed: 2.5, stands: 0, cools: 40, color: '#85898f', roughness: 0.35, opacity: 1 },
  mud: { dense: 1700, speed: 1.6, stands: 0.1, cools: 0, color: '#5d4731', roughness: 0.42, opacity: 1 },
  oil: { dense: 900, speed: 2.5, stands: 0, cools: 0, color: '#0b0a09', roughness: 0.08, opacity: 1 },
  honey: { dense: 1400, speed: 0.6, stands: 0, cools: 0, color: '#c47a0e', roughness: 0.1, opacity: 0.92 },
  slime: { dense: 1100, speed: 0.8, stands: 0.03, cools: 0, color: '#57b53a', roughness: 0.14, opacity: 0.94 },
}
