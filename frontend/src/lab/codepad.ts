import { answerPictures } from './stage/picture'
import type { LabCodepadOptions, LabSliderOptions } from '../types/lab'

// A small editor with a terminal, for an experiment that is code to read, change and run (ADR-0188). The code is JavaScript and runs here, in the closed frame,
// when Start is pressed: it has print, sleep and ask, a picture to draw on and sliders for its values. A slider that is moved runs it again. Stop ends it at its next print, sleep or ask; a loop that calls none
// of them holds the frame, and is ended by the Lab's Start again, which makes the frame afresh.

const HEIGHT = 260
const INDENT = '  '
const MOST_LINES = 1000
const STOPPED = 'Stopped.'
/** A picture without a size of its own, and the longest side a browser is sure to draw. */
const PICTURE = { width: 480, height: 320 }
const LONGEST_SIDE = 4096
/** A slider without an end of its own goes this far, and one between broken numbers has so many steps. */
const SLIDER_MAX = 100
const SLIDER_STEPS = 100
class Stopped extends Error {}

const element = <K extends keyof HTMLElementTagNameMap>(tag: K, css = '', text = '') => {
  const e = document.createElement(tag)
  e.style.cssText = css
  e.textContent = text
  return e
}
const MONO = 'font:13px/1.5 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;'
const BOX = 'border:1px solid var(--line);border-radius:4px;background:var(--panel);'

function shown(value: unknown): string {
  if (typeof value === 'string') return value
  if (value instanceof Error) return `${value.name}: ${value.message}`
  try {
    const text = typeof value === 'object' && value !== null ? JSON.stringify(value, (_k, v: unknown) => (typeof v === 'bigint' ? `${v}n` : v), 2) : undefined
    return text ?? String(value)
  } catch {
    return String(value)
  }
}

const side = (asked: unknown, usual: number) => (typeof asked === 'number' && Number.isFinite(asked) ? Math.round(Math.max(1, Math.min(LONGEST_SIDE, asked))) : usual)

/** What the programs of a pad draw on and are set by. Both are made when a program asks for them and stay from one run to the next, so that a slider is not
 * taken from under the finger that moves it; `tidy` takes away what the last run did not ask for. `moved` is told when a slider was. */
function board(moved: () => void) {
  const sliders = element('div')
  sliders.className = 'row'
  const drawing = element('div')
  let canvas: HTMLCanvasElement | null = null
  let drew = false
  const kept = new Map<string, { row: HTMLElement; input: HTMLInputElement; given: string; asked: boolean }>()

  function sliderOf(label: string, start: number, { min = 0, max = Math.max(SLIDER_MAX, start * 2), step }: LabSliderOptions) {
    const by = step ?? ([start, min, max].every(Number.isInteger) ? 1 : (max - min) / SLIDER_STEPS)
    const given = [start, min, max, by].join()
    const had = kept.get(label)
    // Another start or other ends in the code are what counts now, and not where the slider was left.
    if (had?.given === given) return had
    had?.row.remove()
    const row = element('label', 'display:flex;align-items:center;gap:6px')
    const input = element('input')
    Object.assign(input, { type: 'range', min: String(min), max: String(max), step: String(by) })
    input.value = String(start)
    input.setAttribute('aria-label', label)
    const value = element('output', 'font-variant-numeric:tabular-nums', input.value)
    input.addEventListener('input', () => { value.textContent = input.value; moved() })
    row.append(element('span', '', label), input, value)
    sliders.append(row)
    const made = { row, input, given, asked: true }
    kept.set(label, made)
    return made
  }
  return {
    parts: [sliders, drawing],
    begin() {
      drew = false
      for (const s of kept.values()) s.asked = false
    },
    tidy() {
      if (!drew) { canvas?.remove(); canvas = null }
      for (const [label, s] of kept) if (!s.asked) { s.row.remove(); kept.delete(label) }
    },
    picture(width?: number, height?: number) {
      drew = true
      if (!canvas) {
        canvas = element('canvas', 'display:block;max-width:100%;border-radius:4px')
        canvas.setAttribute('role', 'img')
        canvas.setAttribute('aria-label', 'What the program draws')
        drawing.append(canvas)
      }
      // This empties it as well, in the same moment as the program draws anew, so nothing flickers.
      canvas.width = side(width, PICTURE.width)
      canvas.height = side(height, PICTURE.height)
      return canvas.getContext('2d')
    },
    slider(label: unknown, start: unknown = 0, options: LabSliderOptions = {}) {
      const s = sliderOf(String(label), Number(start) || 0, options)
      s.asked = true
      return Number(s.input.value)
    },
  }
}

export function codepad(host: Element, options: LabCodepadOptions = {}) {
  const box = element('div', 'display:flex;flex-direction:column;gap:8px')
  const bar = element('div')
  bar.className = 'row'
  const [start, stop, clear, hide] = ['Start', 'Stop', 'Clear', ''].map((text) => {
    const b = element('button', '', text)
    b.type = 'button'
    return b
  }) as [HTMLButtonElement, HTMLButtonElement, HTMLButtonElement, HTMLButtonElement]
  start.className = 'primary'
  stop.disabled = true
  const status = element('span')
  status.className = 'muted'
  status.setAttribute('role', 'status')
  bar.append(start, stop, clear, hide, status)

  const frame = element('div', `${BOX}display:flex;overflow:hidden;height:${options.height ?? HEIGHT}px`)
  const lines = element('pre', `${MONO}margin:0;padding:8px 6px;min-width:3em;text-align:right;color:var(--muted);overflow:hidden;user-select:none`)
  lines.setAttribute('aria-hidden', 'true')
  const editor = element('textarea', `${MONO}flex:1;min-width:0;border:0;border-radius:0;padding:8px;resize:none;white-space:pre;overflow:auto;background:transparent;tab-size:2`)
  editor.setAttribute('aria-label', 'Code')
  editor.spellcheck = false
  editor.value = (options.code ?? '').replace(/^\n/, '')
  frame.append(lines, editor)
  const number = () => { lines.textContent = editor.value.split('\n').map((_l, i) => i + 1).join('\n') }
  editor.addEventListener('input', number)
  editor.addEventListener('scroll', () => { lines.scrollTop = editor.scrollTop })
  // Tab indents; Escape first lets the keyboard leave the editor.
  let leaving = false
  editor.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') leaving = true
    else if (e.key === 'Tab' && !e.shiftKey && !leaving) {
      e.preventDefault()
      editor.setRangeText(INDENT, editor.selectionStart, editor.selectionEnd, 'end')
      number()
    } else if (e.key !== 'Shift') leaving = false
  })
  number()

  const terminal = element('div', `${BOX}${MONO}padding:8px;height:180px;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere`)
  terminal.setAttribute('role', 'log')
  terminal.setAttribute('aria-label', 'Terminal')
  terminal.tabIndex = 0
  const showTerminal = (on: boolean) => {
    terminal.hidden = !on
    terminal.style.display = on ? '' : 'none'
    hide.textContent = on ? 'Hide terminal' : 'Show terminal'
    hide.setAttribute('aria-expanded', String(on))
  }
  hide.addEventListener('click', () => showTerminal(terminal.hidden))
  showTerminal(options.terminal !== false)

  // Lines wait for the next picture, so a program that prints in a loop costs one change of the page and not thousands.
  let waiting: HTMLElement[] = []
  const flush = () => {
    if (!waiting.length) return
    const down = terminal.scrollTop + terminal.clientHeight >= terminal.scrollHeight - 8
    terminal.append(...waiting.slice(-MOST_LINES))
    waiting = []
    while (terminal.childElementCount > MOST_LINES) terminal.firstElementChild!.remove()
    if (down) terminal.scrollTop = terminal.scrollHeight
  }
  const write = (text: string, colour = '') => {
    if (!waiting.length) requestAnimationFrame(flush)
    waiting.push(element('div', colour && `color:var(${colour})`, text || ' '))
    if (waiting.length > 2 * MOST_LINES) waiting = waiting.slice(-MOST_LINES)
  }

  let run = 0
  let ran = ''
  let end: (() => void) | null = null
  // However many moves of a slider come before the page is free again, they are one run.
  let again = 0
  const shows = board(() => { again ||= window.setTimeout(() => { void begin() }) })
  const notAgain = () => { clearTimeout(again); again = 0 }
  const finish = (said: string) => {
    run++
    end = null
    start.disabled = false
    stop.disabled = true
    status.textContent = said
  }
  async function begin() {
    const mine = ++run
    notAgain()
    // The run before this one may wait in a sleep.
    end?.()
    end = null
    const alive = () => { if (mine !== run) throw new Stopped() }
    // An animation never ends, so what other code left on the board goes at its first wait, when it has asked for what it needs.
    let edited = editor.value !== ran
    ran = editor.value
    const held = <T>(wait: (done: (value: T) => void) => void) => new Promise<T>((done, fail) => {
      alive()
      if (edited) shows.tidy()
      edited = false
      end = () => fail(new Stopped())
      wait(done)
    }).finally(() => { if (mine === run) end = null })
    const say = (colour = '') => (...values: unknown[]) => { alive(); write(values.map(shown).join(' '), colour) }
    const print = say()
    const picture = (width?: number, height?: number) => { alive(); return shows.picture(width, height) }
    const slider = (label: unknown, start?: unknown, options?: LabSliderOptions) => { alive(); return shows.slider(label, start, options) }
    const sleep = (ms = 0) => held<void>((done) => { setTimeout(done, ms) })
    const ask = (words = '') => held<string>((done) => {
      flush()
      const form = element('form', 'display:flex;gap:6px;align-items:center')
      const field = element('input', `${MONO}flex:1;min-width:0`)
      field.setAttribute('aria-label', words || 'Input')
      form.append(element('span', '', words), field)
      form.addEventListener('submit', (e) => { e.preventDefault(); form.remove(); write(`${words} ${field.value}`); done(field.value) })
      showTerminal(true)
      terminal.append(form)
      field.focus()
    })
    terminal.replaceChildren()
    waiting = []
    start.disabled = true
    stop.disabled = false
    status.textContent = 'Running'
    const began = performance.now()
    // The page shows that it runs before a program without a pause takes over.
    await new Promise((done) => setTimeout(done))
    if (mine !== run) return
    shows.begin()
    try {
      // The second brackets let a program use these names for things of its own.
      const program = (0, eval)(`(async (print, sleep, ask, picture, slider, console) => {{\n${editor.value}\n}})`) as (...given: unknown[]) => Promise<unknown>
      const result = await program(print, sleep, ask, picture, slider, { log: print, info: print, debug: print, table: print, warn: say('--accent'), error: say('--bad') })
      if (mine !== run) return
      if (result !== undefined) print(result)
      shows.tidy()
      finish(`Done in ${((performance.now() - began) / 1000).toFixed(2)} s`)
    } catch (e) {
      if (mine !== run || e instanceof Stopped) return
      write(shown(e), '--bad')
      finish('Ended with an error')
    }
  }
  start.addEventListener('click', () => { void begin() })
  stop.addEventListener('click', () => {
    const wake = end
    notAgain()
    finish(STOPPED)
    terminal.querySelector('form')?.remove()
    write(STOPPED, '--muted')
    wake?.()
  })
  clear.addEventListener('click', () => { terminal.querySelectorAll('div').forEach((line) => { line.remove() }); waiting = [] })

  box.append(bar, frame, ...shows.parts, terminal)
  host.append(box)
  return { get code() { return editor.value }, set code(text: string) { editor.value = text; number() }, start: begin, print: write }
}

// A page with a code pad has no player, which answers this for the others.
answerPictures()
// Its pages have no player (player.ts), and one that says how it starts again all the same must not stop there.
Object.assign(globalThis, { codepad, onRestart: (globalThis as { onRestart?: unknown }).onRestart ?? (() => {}) })
