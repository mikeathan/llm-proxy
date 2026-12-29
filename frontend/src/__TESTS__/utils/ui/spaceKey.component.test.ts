import { afterEach, describe, expect, it, vi } from 'vitest'
import { watchSpace } from '../../../utils/ui/spaceKey'

let stop = () => {}
afterEach(() => { stop(); document.body.innerHTML = '' })

const press = (at: Element, more: KeyboardEventInit = {}) => {
  const e = new KeyboardEvent('keydown', { key: ' ', bubbles: true, cancelable: true, ...more })
  at.dispatchEvent(e)
  return e
}
const added = (html: string) => {
  document.body.innerHTML = html
  return document.body.querySelector('[data-at]') ?? document.body.firstElementChild!
}
const watch = () => {
  const toggle = vi.fn()
  stop = watchSpace(toggle)
  return toggle
}

describe('Space plays and pauses', () => {
  it.each(['<div></div>', '<input type="range">', '<canvas tabindex="0"></canvas>'])('from %s, without scrolling', (html) => {
    const toggle = watch()
    expect(press(added(html)).defaultPrevented).toBe(true)
    expect(toggle).toHaveBeenCalledOnce()
  })
  it.each(['<textarea></textarea>', '<input type="text">', '<select></select>', '<div contenteditable="true"></div>', '<div role="dialog"><button data-at>Yes</button></div>'])('not from %s', (html) => {
    const toggle = watch()
    expect(press(added(html)).defaultPrevented).toBe(false)
    expect(toggle).not.toHaveBeenCalled()
  })
  it('takes a button that was clicked, and leaves one reached by the keyboard to press itself', () => {
    const toggle = watch()
    const button = added('<button>Row</button>')
    button.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    expect(press(button).defaultPrevented).toBe(true)
    expect(toggle).toHaveBeenCalledOnce()
    button.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
    expect(press(button).defaultPrevented).toBe(false)
    expect(toggle).toHaveBeenCalledOnce()
  })
  it('leaves a button that was never clicked, though no key that moved to it was heard', () => {
    const toggle = watch()
    expect(press(added('<button>View tools</button>')).defaultPrevented).toBe(false)
    expect(toggle).not.toHaveBeenCalled()
  })
  it('toggles once while held, leaves it with a modifier or once taken, and stops when told', () => {
    const toggle = watch()
    const at = added('<div></div>')
    expect(press(at, { repeat: true }).defaultPrevented).toBe(true)
    press(at, { ctrlKey: true })
    const taken = (e: Event) => e.preventDefault()
    at.addEventListener('keydown', taken)
    press(at)
    at.removeEventListener('keydown', taken)
    stop()
    press(at)
    expect(toggle).not.toHaveBeenCalled()
  })
})
