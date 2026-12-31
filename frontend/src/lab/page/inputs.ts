import type { LabFrameClock } from '../../types/lab'
import type { LabInput, LabInputHandle, LabInputKind, LabInputOptions, LabInputRun } from '../../types/lab/frame'

// The inputs of an experiment (ADR-0200): inputs.slider(label, options, run) and its like. A page that builds its own sliders puts them under a tall picture, out
// of view, each page in its own way. Here the experiment only says what it has; the page round the frame lays it out, beside the picture where there is room.

type Value = number | string | boolean
interface Held { input: LabInput; run?: (value: Value | undefined) => void }
interface World { say: (message: object) => void; clock?: Pick<LabFrameClock, 'time' | 'seeking' | 'playing' | 'look' | 'nextFrame'> }

const STEPS = 100
const known = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v)

export function inputsOf({ say, clock }: World) {
  const all: Held[] = []
  let saying = false
  /** All that is said in one stretch of the script goes out once. */
  const tell = () => {
    if (saying) return
    saying = true
    const send = () => {
      saying = false
      say({ type: 'lab-inputs', inputs: all.map(({ input }) => input) })
    }
    if (clock) clock.nextFrame(send)
    else queueMicrotask(send)
  }
  /** The value as this input can have it; undefined for one it cannot. */
  const fits = ({ kind, min, max, options }: LabInput, value: unknown): Value | undefined => {
    if (kind === 'slider') return known(value) ? Math.min(max!, Math.max(min!, value)) : undefined
    if (kind === 'choice') return options!.find((o) => o === String(value))
    return kind === 'switch' ? !!value : undefined
  }
  function add(kind: LabInputKind, label: string, more: Partial<LabInput>, run?: LabInputRun): LabInputHandle {
    const input: LabInput = { id: String(all.length), kind, label: String(label), ...more }
    input.start = input.value
    all.push({ input, run: run as Held['run'] })
    tell()
    return {
      get value() { return input.value },
      set value(next) {
        const to = fits(input, next)
        if (to === undefined || to === input.value) return
        input.value = to
        tell()
      },
    }
  }
  /** Models leave the options out, or give the function in their place. */
  const read = (options: unknown, run: unknown): [LabInputOptions, LabInputRun | undefined] =>
    (typeof options === 'function' ? [{}, options as LabInputRun] : [(options ?? {}) as LabInputOptions, typeof run === 'function' ? (run as LabInputRun) : undefined])

  function move(held: Held, value: Value | undefined) {
    held.input.value = value
    // What the page does here is its own code, which may set the camera: a view that is held stays (hold.ts). A choice or a button is the owner asking for what it shows.
    const keep = (globalThis as { labHold?: (run: () => void, asked?: boolean) => void }).labHold
    if (keep) keep(() => held.run?.(value), held.input.kind === 'choice' || held.input.kind === 'button')
    else held.run?.(value)
    // The picture shows it at once, also while time stands still.
    clock?.look(true)
  }
  return {
    slider(label: string, options?: LabInputOptions, run?: LabInputRun) {
      const [given, does] = read(options, run)
      const min = known(given.min) ? given.min : 0
      const max = known(given.max) && given.max > min ? given.max : min + 1
      const value = known(given.value) ? Math.min(max, Math.max(min, given.value)) : (min + max) / 2
      return add('slider', label, { min, max, step: known(given.step) && given.step > 0 ? given.step : (max - min) / STEPS, value, ...(given.unit ? { unit: String(given.unit) } : {}) }, does)
    },
    choice(label: string, options?: LabInputOptions, run?: LabInputRun) {
      const [given, does] = read(Array.isArray(options) ? { options } : options, run)
      const names = (given.options ?? []).map(String)
      return add('choice', label, { options: names, value: names.find((o) => o === String(given.value)) ?? names[0] }, does)
    },
    switch(label: string, options?: LabInputOptions, run?: LabInputRun) {
      const [given, does] = read(options, run)
      return add('switch', label, { value: !!given.value }, does)
    },
    button(label: string, run?: () => void) { add('button', label, {}, run) },
    /** What the page round the frame says: one was moved or pressed, or all go back to their start. */
    hear(data: { type?: string; id?: unknown; value?: unknown }) {
      if (data?.type === 'lab-inputs-reset') {
        for (const held of all) if (held.input.value !== held.input.start) move(held, held.input.start)
        return tell()
      }
      if (data?.type !== 'lab-input') return
      const held = all.find(({ input }) => input.id === data.id)
      if (!held) return
      if (held.input.kind === 'button') {
        move(held, undefined)
        if (clock && clock.time === 0 && !clock.seeking) clock.playing = true
        return
      }
      const to = fits(held.input, data.value)
      if (to === undefined || to === held.input.value) return
      move(held, to)
      tell()
    },
  }
}
