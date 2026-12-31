import type { LabSceneShares } from '../../types/lab'

/**
 * Whether there is no air here (ADR-0215), asked when something happens and not when a scene begins: a place without any (fx.world on the moon or in
 * space), or worlds of fx.space with nothing of a place under a sky among them: no land, city, sky (fx.sky), water, weather or fx.world.
 */
export const airless = (s: LabSceneShares): boolean => !!(s.vacuum || (s.orbit && !s.land && !s.city && !s.air && !s.sea && !s.world && s.rain === undefined && s.murk === undefined))
