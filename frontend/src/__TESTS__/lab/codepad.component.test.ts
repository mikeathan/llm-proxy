import { afterEach, beforeEach, describe, expect, it } from 'vitest'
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
