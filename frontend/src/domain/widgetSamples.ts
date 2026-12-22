import type { PanelPiece, PieceView } from '../types/panels'

// Values this page makes up, so a widget that is not saved can be looked at before anything of the owner's is read, and in a browser that is given no
// readings. They depend on nothing but the kind of a reading and a step, so they are always called samples where they are shown and hold nothing real.
const PERCENTS = [42, 87, 13]
const NUMBERS = [42, 1280, 7.5]
const POINTS = 12
const ROWS = 3
const PICTURE = `data:image/svg+xml,${encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="320" height="180"><rect width="320" height="180" fill="#888"/><text x="160" y="98" text-anchor="middle" font-family="sans-serif" font-size="24" fill="#fff">sample</text></svg>')}`

const pick = <T>(of: readonly T[], step: number) => of[step % of.length]
const letter = (i: number) => String.fromCharCode(65 + i)

function sampleOf(p: PanelPiece, step: number): PieceView {
  const base = { kind: p.kind, title: p.title }
  switch (p.kind) {
    case 'number': return { ...base, number: pick(p.unit === '%' ? PERCENTS : NUMBERS, step), ...(p.unit ? { unit: p.unit } : {}) }
    case 'status': return step % 2 ? { ...base, value: 'sample: not well', ok: false } : { ...base, value: p.good?.[0] ?? 'sample: well', ok: true }
    case 'text': return { ...base, value: `Sample text ${step + 1}` }
    case 'list': return { ...base, items: Array.from({ length: ROWS }, (_, i) => ({ label: `Sample ${letter(i)}`, value: String(pick(PERCENTS, step + i)) })) }
    case 'table': {
      const columns = p.columns?.length ? p.columns.map((c) => c.label) : ['Name', 'Value']
      const keys = Array.from({ length: ROWS }, (_, row) => columns.map((_c, col) => (col ? pick(NUMBERS, step + row + col) : null)))
      return { ...base, columns, keys, rows: keys.map((cells, row) => cells.map((n) => (n === null ? `Sample ${letter(row)}` : String(n)))) }
    }
    case 'chart': return { ...base, points: Array.from({ length: POINTS }, (_, i) => ({ x: `${String(i * 2).padStart(2, '0')}:00`, y: Math.round(50 + 35 * Math.sin((i + step) / 2)) })) }
    case 'image': return { ...base, image: PICTURE }
    default: return { ...base, problem: 'no sample' }
  }
}

/** Made-up readings of the kinds and names a widget would be given; another step gives other values. */
export const sampleReadings = (pieces: readonly PanelPiece[], step = 0): PieceView[] => pieces.map((p) => sampleOf(p, step))
