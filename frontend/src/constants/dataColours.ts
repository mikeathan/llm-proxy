// The eight hues for the parts of a whole (a ShareBar, its legend, the group a row belongs to). Written out in full, because Tailwind only
// makes the classes it finds in the source. A ninth part and the rest are drawn in the neutral ink: more hues would not be told apart.
import type { DataColour } from '../types/ui'

const COLOURS: readonly DataColour[] = [
  { fill: 'bg-data-1', tile: 'bg-data-1/15 text-data-1' },
  { fill: 'bg-data-2', tile: 'bg-data-2/15 text-data-2' },
  { fill: 'bg-data-3', tile: 'bg-data-3/15 text-data-3' },
  { fill: 'bg-data-4', tile: 'bg-data-4/15 text-data-4' },
  { fill: 'bg-data-5', tile: 'bg-data-5/15 text-data-5' },
  { fill: 'bg-data-6', tile: 'bg-data-6/15 text-data-6' },
  { fill: 'bg-data-7', tile: 'bg-data-7/15 text-data-7' },
  { fill: 'bg-data-8', tile: 'bg-data-8/15 text-data-8' },
]
export const DATA_NEUTRAL: DataColour = { fill: 'bg-text-decorative', tile: 'bg-surface-active text-muted' }

/** The colour of the nth part, counted from 0; null is a part with no hue of its own. */
export const dataColour = (index: number | null): DataColour => (index === null ? DATA_NEUTRAL : (COLOURS[index] ?? DATA_NEUTRAL))
