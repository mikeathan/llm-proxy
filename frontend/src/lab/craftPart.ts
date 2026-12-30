import { ship } from './craft/craft'
import { vehicle } from './craft/vehicles'

// Ships and vehicles (ADR-0207), a part of their own: only a page that names one is handed them.
Object.assign((globalThis as unknown as { fx: object }).fx, { ship, vehicle })
