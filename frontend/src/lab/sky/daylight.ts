import type { LabStage } from '../../types/lab'

// How light it is for what hangs in the air and shines with nothing of its own: smoke, rain, snow and dust.

/** What there is without any sun, and how much the sun of a stage adds for its strength. */
const [LEFT, GIVES] = [0.1, 0.36]
/** A clear day's: the sun of a stage that asks for nothing. */
const DAY = LEFT + 2.2 * GIVES

/** By night it is dim, and a low sun that is not white gives less. */
export const lightOf = ({ intensity, color }: Pick<NonNullable<LabStage['sun']>, 'intensity' | 'color'>) => LEFT + intensity * GIVES * (0.3 * color.r + 0.6 * color.g + 0.1 * color.b)

/** The same as a share of a clear day, 0 to 1. A stage without a sun is lit by lamps of its own, of which nothing is known here. */
export const shareOfDay = (sun: LabStage['sun'] | undefined) => (sun ? Math.min(1, lightOf(sun) / DAY) : 1)
