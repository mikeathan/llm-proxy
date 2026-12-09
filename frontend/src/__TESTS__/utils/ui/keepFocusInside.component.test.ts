import { afterEach, describe, expect, it } from 'vitest'
import { keepFocusInside, trapTab } from '../../../utils/ui/keepFocusInside'

// A dialog that says aria-modal keeps Tab inside it: from its last control Tab goes to the first, Shift+Tab from the
// first goes to the last, and focus that has escaped is brought back.
function dialog(html: string): HTMLElement {
  const root = document.createElement('div')
  root.innerHTML = html
  document.body.append(root)
  return root
}
function tab(root: HTMLElement, shiftKey = false): KeyboardEvent {
  const e = new KeyboardEvent('keydown', { key: 'Tab', shiftKey, cancelable: true })
  keepFocusInside(root, e)
  return e
}

describe('keepFocusInside', () => {
  afterEach(() => { document.body.innerHTML = '' })

  it('wraps Tab from the last control to the first, and Shift+Tab back', () => {
    const root = dialog('<button id="a">a</button><input id="b"><button id="c">c</button>')
    root.querySelector<HTMLElement>('#c')!.focus()
    expect(tab(root).defaultPrevented).toBe(true)
    expect(document.activeElement?.id).toBe('a')
    expect(tab(root, true).defaultPrevented).toBe(true)
    expect(document.activeElement?.id).toBe('c')
  })

  it('leaves Tab alone between controls in the middle', () => {
    const root = dialog('<button id="a">a</button><button id="b">b</button><button id="c">c</button>')
    root.querySelector<HTMLElement>('#b')!.focus()
    expect(tab(root).defaultPrevented).toBe(false)
  })

  it('brings focus back when it is outside the dialog', () => {
    const outside = document.createElement('button')
    document.body.append(outside)
    const root = dialog('<button id="a">a</button><button id="b">b</button>')
    outside.focus()
    tab(root)
    expect(document.activeElement?.id).toBe('a')
  })

  it('skips disabled controls and those inside a folded section, but not its summary', () => {
    const root = dialog('<button id="a">a</button><details><summary id="s">more</summary><button id="hidden">x</button></details><button id="z" disabled>z</button>')
    root.querySelector<HTMLElement>('#s')!.focus()
    tab(root)
    expect(document.activeElement?.id).toBe('a')
  })

  it('does nothing without a root', () => {
    expect(tab(null as unknown as HTMLElement).defaultPrevented).toBe(false)
  })

  it('trapTab works on the element it is bound to', () => {
    const root = dialog('<button id="a">a</button><button id="b">b</button>')
    root.addEventListener('keydown', trapTab)
    root.querySelector<HTMLElement>('#b')!.focus()
    root.querySelector<HTMLElement>('#b')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }))
    expect(document.activeElement?.id).toBe('a')
  })
})
