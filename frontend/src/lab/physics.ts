import RAPIER from '@dimforge/rapier3d-compat'
import type { LabFrameClock, LabStage } from '../types/lab'
import type { LabWorldOptions } from '../types/lab/physics'
import { worldOf } from './physics/world'

// The physics of the Lab's frame (ADR-0193), a part of its own: 4 MB that only a page which names fx.world is handed. The engine starts while the page's own
// code runs; the clock of the frame opens when it is there.

const starting = RAPIER.init().then(() => RAPIER)
// A page without a world does not fall over an engine that did not start.
starting.catch(() => {})

const world = (stage: LabStage, options?: LabWorldOptions) => worldOf(starting, stage, options, (globalThis as { labClock?: LabFrameClock }).labClock)

Object.assign((globalThis as unknown as { fx: object }).fx, { world })
