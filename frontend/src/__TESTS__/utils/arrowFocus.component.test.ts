import { afterEach, describe, expect, it } from 'vitest'
import { arrowFocus } from '../../utils/ui/arrowFocus'

function menu() {
  document.body.innerHTML = '<div id="m"><button id="a">A</button><button id="b" disabled>B</button><a id="c" href="#c">C</a><button id="d">D</button></div>'
  const root = document.getElementById('m')!
  root.addEventListener('keydown', (e) => arrowFocus(e))
  return root
}
const press = (el: HTMLElement, key: string) => el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))

describe('arrowFocus', () => {
  afterEach(() => { document.body.innerHTML = '' })

  it('moves down, skips a disabled control and wraps at the end', () => {
    menu()
    const a = document.getElementById('a')!
    a.focus()
    press(a, 'ArrowDown')
    expect(document.activeElement?.id).toBe('c')
    press(document.activeElement as HTMLElement, 'ArrowDown')
    expect(document.activeElement?.id).toBe('d')
    press(document.activeElement as HTMLElement, 'ArrowDown')
    expect(document.activeElement?.id).toBe('a')
  })

  it('moves up and wraps to the last control', () => {
    menu()
    const a = document.getElementById('a')!
    a.focus()
    press(a, 'ArrowUp')
    expect(document.activeElement?.id).toBe('d')
  })

  it('goes to the ends with Home and End and ignores other keys', () => {
    menu()
    const c = document.getElementById('c')!
    c.focus()
    press(c, 'End')
    expect(document.activeElement?.id).toBe('d')
    press(document.activeElement as HTMLElement, 'Home')
    expect(document.activeElement?.id).toBe('a')
    const e = new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true })
    document.getElementById('a')!.dispatchEvent(e)
    expect(e.defaultPrevented).toBe(false)
  })

  it('starts at the first or last control when focus is outside the list', () => {
    const root = menu()
    press(root, 'ArrowDown')
    expect(document.activeElement?.id).toBe('a')
    press(root, 'ArrowUp')
    expect(document.activeElement?.id).toBe('d')
  })
})
