import type { LabCodepadOptions } from '../types/lab'

// A small editor with a terminal, for an experiment that is code to read, change and run (ADR-0188). The code is JavaScript and runs here, in the closed frame,
// when Start is pressed: it has print, sleep and ask, and nothing of the page around it. Stop ends it at its next print, sleep or ask; a loop that calls none
// of them holds the frame, and is ended by the Lab's Start again, which makes the frame afresh.

const HEIGHT = 260
const INDENT = '  '
const MOST_LINES = 1000
const STOPPED = 'Stopped.'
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
  let end: (() => void) | null = null
  const finish = (said: string) => {
    run++
    end = null
    start.disabled = false
    stop.disabled = true
    status.textContent = said
  }
  async function begin() {
    const mine = ++run
    const alive = () => { if (mine !== run) throw new Stopped() }
    const held = <T>(wait: (done: (value: T) => void) => void) => new Promise<T>((done, fail) => {
      alive()
      end = () => fail(new Stopped())
      wait(done)
    }).finally(() => { if (mine === run) end = null })
    const say = (colour = '') => (...values: unknown[]) => { alive(); write(values.map(shown).join(' '), colour) }
    const print = say()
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
    try {
      const program = (0, eval)(`(async (print, sleep, ask, console) => {\n${editor.value}\n})`) as (...given: unknown[]) => Promise<unknown>
      const result = await program(print, sleep, ask, { log: print, info: print, debug: print, table: print, warn: say('--accent'), error: say('--bad') })
      if (mine !== run) return
      if (result !== undefined) print(result)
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
    finish(STOPPED)
    terminal.querySelector('form')?.remove()
    write(STOPPED, '--muted')
    wake?.()
  })
  clear.addEventListener('click', () => { terminal.querySelectorAll('div').forEach((line) => { line.remove() }); waiting = [] })

  box.append(bar, frame, terminal)
  host.append(box)
  return { get code() { return editor.value }, set code(text: string) { editor.value = text; number() }, start: begin, print: write }
}

// Its pages have no player (player.ts), and one that says how it starts again all the same must not stop there.
Object.assign(globalThis, { codepad, onRestart: (globalThis as { onRestart?: unknown }).onRestart ?? (() => {}) })
