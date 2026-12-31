import type { LabWorldKind, LabWorldLook, LabWorldName } from '../../types/lab/space'

// What each world looks like: the four colours its ground goes through, from low to high or from band to band, and what lies round it.

const CRATERED = { ground: 'rocky', relief: 0.7, craters: 1 } as const
export const LOOKS: Record<LabWorldName | LabWorldKind, LabWorldLook> = {
  mercury: { ...CRATERED, colors: ['#4d4743', '#7a716a', '#99908a', '#c2b9b0'] },
  venus: { ground: 'gas', colors: ['#c79a55', '#e0bd7c', '#eed9a6', '#f5e8c6'], bands: 2.5, curls: 1.6, air: '#f2dca4', high: 0.05 },
  earth: { ground: 'earth', colors: ['#0a2a52', '#14507f', '#3f6b34', '#b89a62'], relief: 0.55, ice: 0.5, clouds: 0.55, air: '#6fb0ff', high: 0.05 },
  moon: { ...CRATERED, colors: ['#55534f', '#83807b', '#a5a19b', '#cfcbc4'] },
  mars: { ground: 'rocky', colors: ['#5c2e1c', '#9a4f2c', '#bf6d40', '#dba070'], relief: 0.8, craters: 0.35, ice: 0.25, air: '#e8a987', high: 0.03 },
  jupiter: { ground: 'gas', colors: ['#8a5a3c', '#c99a6b', '#e6d2b0', '#f2ead9'], bands: 9, curls: 1, storm: '#b5532f', air: '#e8cfa8', high: 0.02 },
  saturn: { ground: 'gas', colors: ['#b0915f', '#d4b983', '#e6d3a3', '#f0e4c4'], bands: 11, curls: 0.35, air: '#ead9ac', high: 0.02, rings: { from: 1.24, to: 2.27, color: '#d8c6a0', kind: 'saturn' } },
  uranus: { ground: 'gas', colors: ['#8fcdd6', '#a4dbe1', '#b6e5e8', '#c6eef0'], bands: 3, curls: 0.15, air: '#bdeef2', high: 0.03, rings: { from: 1.6, to: 2, color: '#7d8a8f', kind: 'thin' } },
  neptune: { ground: 'gas', colors: ['#24429c', '#335cc0', '#4874d2', '#7fa3e8'], bands: 5, curls: 0.7, storm: '#1f357e', air: '#7ea6ff', high: 0.03 },
  pluto: { ground: 'rocky', colors: ['#4e3a2e', '#94765f', '#c9b39b', '#ece1d2'], relief: 0.4, craters: 0.3, ice: 0.3 },
  rocky: { ...CRATERED, colors: ['#4a423c', '#75685e', '#9b8b7c', '#bfb1a1'] },
  gas: { ground: 'gas', colors: ['#6b4a86', '#9a72ad', '#c9a3cf', '#ead5ea'], bands: 8, curls: 1, air: '#d9b8f0', high: 0.03 },
  ice: { ground: 'rocky', colors: ['#7fa6c4', '#b3d0e2', '#d6e8f2', '#f6fbff'], relief: 0.5, craters: 0.15, ice: 0.6, air: '#cfeaff', high: 0.03 },
  lava: { ground: 'lava', colors: ['#120c0b', '#2a1d1a', '#ff5a14', '#ffc04a'], relief: 1, craters: 0.2, air: '#ff8a50', high: 0.04 },
  ocean: { ground: 'ocean', colors: ['#08294f', '#0f4f7d', '#4b7a42', '#c2ab74'], relief: 0.5, ice: 0.4, clouds: 0.6, air: '#7cc0ff', high: 0.05 },
}
