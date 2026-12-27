import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { codepad } from '../../lab/codepad'

const until = async (holds: () => boolean) => { for (let i = 0; i < 100 && !holds(); i++) await new Promise((done) => setTimeout(done, 10)) }
let host: HTMLElement
const button = (name: string) => [...host.querySelectorAll('button')].find((b) => b.textContent === name)!
const terminal = () => host.querySelector('[role="log"]')!
const status = () => host.querySelector('[role="status"]')!.textContent

describe('the editor with a terminal', () => {
  beforeEach(() => { host = document.createElement('div'); document.body.append(host) })
  afterEach(() => host.remove())

  it('runs nothing before Start, then prints and says it is done', async () => {
    codepad(host, { code: 'console.log("a", { b: 1 })\nreturn 7' })
    await new Promise((done) => setTimeout(done, 40))
    expect(terminal().textContent).toBe('')
    button('Start').click()
    await until(() => !!status()?.startsWith('Done'))
    await until(() => terminal().childElementCount === 2)
    expect(terminal().textContent).toMatch(/^a \{\s*"b": 1\s*\}7$/)
    expect(button('Start').disabled).toBe(false)
  })

  it('stops a program that waits, for good', async () => {
    codepad(host, { code: 'for (let i = 0; ; i++) { print(i); await sleep(5) }' })
    button('Start').click()
    await until(() => terminal().childElementCount > 2)
    button('Stop').click()
    await until(() => terminal().textContent!.endsWith('Stopped.'))
    const lines = terminal().childElementCount
    await new Promise((done) => setTimeout(done, 60))
    expect(terminal().childElementCount).toBe(lines)
    expect(status()).toBe('Stopped.')
  })

  it('does not begin a program that was stopped before its first line', async () => {
    const seen = globalThis as { ran?: boolean }
    codepad(host, { code: 'globalThis.ran = true' })
    button('Start').click()
    button('Stop').click()
    await new Promise((done) => setTimeout(done, 30))
    expect(seen.ran).toBeUndefined()
  })

  it('shows an error, asks for a line, and hides its terminal', async () => {
    codepad(host, { code: 'print("hi " + await ask("Name?"))\nnope()' })
    button('Start').click()
    await until(() => !!terminal().querySelector('input'))
    terminal().querySelector('input')!.value = 'Ada'
    terminal().querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await until(() => status() === 'Ended with an error')
    await until(() => terminal().textContent!.includes('ReferenceError'))
    expect(terminal().textContent).toContain('hi Ada')
    button('Hide terminal').click()
    expect((terminal() as HTMLElement).hidden).toBe(true)
    button('Show terminal').click()
    expect((terminal() as HTMLElement).hidden).toBe(false)
  })
})

describe('a program with a picture and sliders', () => {
  const drawn = vi.fn()
  beforeEach(() => {
    host = document.createElement('div')
    document.body.append(host)
    drawn.mockReset()
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation((() => ({ fillRect: drawn })) as never)
  })
  afterEach(() => { host.remove(); vi.restoreAllMocks() })
  const canvas = () => host.querySelector('canvas')
  const sliders = () => [...host.querySelectorAll<HTMLInputElement>('input[type="range"]')]
  const started = async () => { button('Start').click(); await until(() => !!status()?.startsWith('Done') || !!status()?.startsWith('Ended')) }
  const drag = (to: string) => { const s = sliders()[0]!; s.value = to; s.dispatchEvent(new Event('input')) }

  it('has none of them for a program that only prints', async () => {
    codepad(host, { code: 'print(1)' })
    await started()
    expect(canvas()).toBeNull()
    expect(sliders()).toHaveLength(0)
  })

  it('draws on a picture of the size asked for, one for each run, and takes it away when the program no longer draws', async () => {
    const pad = codepad(host, { code: 'const g = picture(320, 200)\ng.fillRect(0, 0, 1, 1)' })
    await started()
    const first = canvas()!
    expect([first.width, first.height, status()!.slice(0, 4)]).toEqual([320, 200, 'Done'])
    await started()
    expect(canvas()).toBe(first)
    expect(drawn).toHaveBeenCalledTimes(2)
    pad.code = 'print(1)'
    await started()
    expect(canvas()).toBeNull()
  })

  it('keeps the size of a picture within what a browser can draw', async () => {
    codepad(host, { code: 'picture(1e9, -5)' })
    await started()
    expect([canvas()!.width, canvas()!.height]).toEqual([4096, 1])
  })

  it('runs again with the new value when a slider moves, and the slider stays the same one under the finger', async () => {
    codepad(host, { code: "print('zoom ' + slider('Zoom', 2, { min: 1, max: 10, step: 0.5 }))" })
    await started()
    await until(() => terminal().textContent === 'zoom 2')
    const held = sliders()[0]!
    expect([held.min, held.max, held.step, held.getAttribute('aria-label')]).toEqual(['1', '10', '0.5', 'Zoom'])
    drag('4.5')
    await until(() => terminal().textContent === 'zoom 4.5')
    expect(terminal().textContent).toBe('zoom 4.5')
    expect(sliders()[0]).toBe(held)
  })

  it('takes the new start of a slider when the code gives it another', async () => {
    const pad = codepad(host, { code: "print(slider('A', 2))" })
    await started()
    drag('7')
    await until(() => terminal().textContent === '7')
    pad.code = "print(slider('A', 30))"
    await started()
    await until(() => terminal().textContent === '30')
    expect(terminal().textContent).toBe('30')
  })

  it('runs only once for a drag, and ends the run that was under way', async () => {
    const seen = globalThis as { runs?: number }
    seen.runs = 0
    codepad(host, { code: "globalThis.runs++\nconst a = slider('A', 1)\nfor (;;) { print(a); await sleep(5) }" })
    button('Start').click()
    await until(() => sliders().length === 1)
    for (const v of ['2', '3', '4']) drag(v)
    await until(() => terminal().textContent!.startsWith('4'))
    expect(seen.runs).toBe(2)
    button('Stop').click()
    await until(() => terminal().textContent!.endsWith('Stopped.'))
    expect(terminal().textContent).not.toMatch(/[123]/)
  })

  it('takes away what the code no longer asks for, also under a program that never ends', async () => {
    const pad = codepad(host, { code: "picture()\nslider('A', 1)\nfor (;;) await sleep(5)" })
    button('Start').click()
    await until(() => sliders().length === 1)
    button('Stop').click()
    pad.code = "slider('B', 1)\nfor (;;) await sleep(5)"
    button('Start').click()
    await until(() => sliders().length === 1 && sliders()[0]!.getAttribute('aria-label') === 'B')
    expect(sliders().map((s) => s.getAttribute('aria-label'))).toEqual(['B'])
    expect(canvas()).toBeNull()
    button('Stop').click()
  })

  it('does not start a program again that Stop has ended', async () => {
    codepad(host, { code: "slider('A', 1)\nfor (;;) await sleep(5)" })
    button('Start').click()
    await until(() => sliders().length === 1)
    drag('2')
    button('Stop').click()
    await new Promise((done) => setTimeout(done, 80))
    expect(status()).toBe('Stopped.')
  })

  it('lets a program use the names for things of its own, as saved ones may', async () => {
    codepad(host, { code: 'const slider = 3, picture = 4\nlet print2 = print\nprint2(slider + picture)' })
    await started()
    await until(() => terminal().textContent === '7')
    expect(terminal().textContent).toBe('7')
  })
})
