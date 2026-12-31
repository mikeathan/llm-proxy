import type { LabStage } from '../types/lab'
import type { LabLandOptions } from '../types/lab/land'
import { land, landOf } from './land/land'
import { life } from './life/life'
import { herdOf } from './life/herd'

// The part of the frame's library with the land round a scene (ADR-0195) and the people and animals on it (ADR-0196). It is put among the effects, which run before it, and a city stands on it.

type Fx = { sky: (stage: LabStage, options: object) => unknown }
const fx = (globalThis as unknown as { fx: Fx }).fx
Object.assign(fx, { land: Object.assign((stage: LabStage, options?: LabLandOptions) => land(stage, fx.sky, options), { of: landOf }), life: Object.assign(life, { of: herdOf }) })
