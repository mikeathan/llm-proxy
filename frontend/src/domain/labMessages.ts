import { LAB_INPUT_WORDS_MAX, LAB_FIGURES_MAX, LAB_INPUTS_MAX, LAB_NOTE_MAX, LAB_NOTES_MAX, LAB_OPTIONS_MAX, LAB_PICTURE_MAX, LAB_UNIT_MAX } from '../constants/lab'
import type { LabFrameMessage, LabInput } from '../types/lab/frame'

// What an experiment says of itself to the page (ADR-0200). It comes from code the owner did not write: it is built anew here from the fields that are known,
// each held to its bounds, and is shown as text and values and never as markup.

const ID = /^\d{1,3}$/
/** An image that holds nothing but points: a drawing (svg) could hold more. */
const PICTURE = /^data:image\/(?:png|jpeg|webp);base64,[A-Za-z0-9+/]+={0,2}$/
const STEPS = 100

const words = (v: unknown, most: number) => (typeof v === 'string' ? v.replace(/\s+/g, ' ').trim().slice(0, most).trim() : '')
const known = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v)

function sliderOf({ value, start, min, max, step, unit }: Record<string, unknown>): Partial<LabInput> | null {
  if (!known(value) || !known(min) || !known(max) || min >= max) return null
  const within = (v: number) => Math.min(max, Math.max(min, v))
  const said = words(unit, LAB_UNIT_MAX)
  return { min, max, step: known(step) && step > 0 ? step : (max - min) / STEPS, value: within(value), start: within(known(start) ? start : value), ...(said ? { unit: said } : {}) }
}
function choiceOf({ value, start, options }: Record<string, unknown>): Partial<LabInput> | null {
  if (!Array.isArray(options)) return null
  const all = [...new Set(options.slice(0, LAB_OPTIONS_MAX).map((o) => words(o, LAB_INPUT_WORDS_MAX)).filter(Boolean))]
  const [now, first] = [words(value, LAB_INPUT_WORDS_MAX), words(start, LAB_INPUT_WORDS_MAX)]
  return all.includes(now) ? { options: all, value: now, start: all.includes(first) ? first : now } : null
}
function inputOf(data: unknown): LabInput | null {
  if (typeof data !== 'object' || data === null) return null
  const said = data as Record<string, unknown>
  const label = words(said.label, LAB_INPUT_WORDS_MAX)
  if (typeof said.id !== 'string' || !ID.test(said.id) || !label) return null
  const as = (kind: LabInput['kind'], more: Partial<LabInput> | null) => more && { id: said.id as string, kind, label, ...more }
  switch (said.kind) {
    case 'slider': return as('slider', sliderOf(said))
    case 'choice': return as('choice', choiceOf(said))
    case 'switch': return as('switch', typeof said.value === 'boolean' ? { value: said.value, start: said.start === true } : null)
    case 'button': return as('button', {})
    default: return null
  }
}

export function parseLabMessage(data: unknown): LabFrameMessage | null {
  if (typeof data !== 'object' || data === null) return null
  const { type, inputs, notes, lines, ask, url } = data as Record<string, unknown>
  if (type === 'lab-camera') return { type: 'camera' }
  if (type === 'lab-marks') return { type: 'marks' }
  if (type === 'lab-inputs' && Array.isArray(inputs)) {
    const found = new Map<string, LabInput>()
    for (const one of inputs.slice(0, LAB_INPUTS_MAX * 2)) {
      const input = inputOf(one)
      if (input && !found.has(input.id) && found.size < LAB_INPUTS_MAX) found.set(input.id, input)
    }
    return { type: 'inputs', inputs: [...found.values()] }
  }
  if (type === 'lab-notes' && Array.isArray(notes)) return { type: 'notes', notes: notes.slice(0, LAB_NOTES_MAX * 2).map((n) => words(n, LAB_NOTE_MAX)).filter(Boolean).slice(0, LAB_NOTES_MAX) }
  if (type === 'lab-figures' && Array.isArray(lines)) return { type: 'figures', lines: lines.slice(0, LAB_FIGURES_MAX * 2).map((n) => words(n, LAB_NOTE_MAX)).filter(Boolean).slice(0, LAB_FIGURES_MAX) }
  if (type === 'lab-picture' && known(ask) && typeof url === 'string' && url.length <= LAB_PICTURE_MAX && (!url || PICTURE.test(url))) return { type: 'picture', ask, url }
  return null
}

/** Whether any input stands elsewhere than at first. */
export const inputsMoved = (inputs: readonly LabInput[]) => inputs.some((i) => i.value !== i.start)
