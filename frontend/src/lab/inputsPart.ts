import { inputsOf } from './page/inputs'
import type { LabFrameClock } from '../types/lab'

// The part of the frame's library that an experiment with inputs is handed: the global `inputs` (inputs.ts).

const { hear, ...inputs } = inputsOf({ say: (message) => window.parent.postMessage(message, '*'), clock: (globalThis as { labClock?: LabFrameClock }).labClock })
window.addEventListener('message', (e: MessageEvent) => { if (e.source === window.parent) hear(e.data) })
Object.assign(globalThis, { inputs })
