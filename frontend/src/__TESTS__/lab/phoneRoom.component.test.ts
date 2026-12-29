import { afterEach, describe, expect, it, vi } from 'vitest'
import { quietText } from '../../lab/phoneRoom'
import { handOverNotes } from '../../lab/notes'
import { hearRoom } from '../../lab/room'

const hidden = (id: string) => document.getElementById(id)!.hasAttribute('data-lab-quiet')
/** As an experiment of the Lab is laid out: the stage's box in the page's own element, and what the page writes under it. */
const page = (under: string) => {
  document.body.innerHTML = `<div id="wrap"><div id="view"><div><canvas data-lab-stage></canvas><button>Tools</button></div></div>${under}</div>`
}
afterEach(() => { document.body.innerHTML = '' })

describe('what stands under the picture on a phone', () => {
  it('hides the words and the figures, and leaves the picture and its tools', () => {
    page('<div id="words" class="card"><p>15 kilotons</p></div><div id="stats" class="grid"><div class="card">79 m</div></div><p id="note">About it</p>')
    quietText(document, true)
    expect([hidden('words'), hidden('stats'), hidden('note'), hidden('view'), hidden('wrap')]).toEqual([true, true, true, false, false])
    expect(document.querySelector('canvas')!.parentElement!.hasAttribute('data-lab-quiet')).toBe(false)
  })
  it('gives all of it back on a wider screen', () => {
    page('<p id="note">About it</p>')
    quietText(document, true)
    quietText(document, false)
    expect(hidden('note')).toBe(false)
  })
  it('keeps what has a graph, a legend or a message of its own', () => {
    page('<div id="graph"><canvas></canvas></div><div id="legend" data-keep>speed</div><p id="alert" role="alert">Lost</p>')
    quietText(document, true)
    expect([hidden('graph'), hidden('legend'), hidden('alert')]).toEqual([false, false, false])
  })
  it('leaves all the text of a page with controls of its own, which the text may answer', () => {
    page('<div><button>Next step</button></div><p id="caption">Step 2: the heart fills</p>')
    quietText(document, true)
    expect(hidden('caption')).toBe(false)
  })
  it('leaves a page without a stage alone', () => {
    document.body.innerHTML = '<canvas></canvas><p id="a">Words</p>'
    quietText(document, true)
    expect(hidden('a')).toBe(false)
  })
  it('is done as the frame hears that it is on a phone, and again for what the page adds later', () => {
    let watch = () => {}
    vi.stubGlobal('ResizeObserver', class { constructor(run: () => void) { watch = run } observe() {} })
    vi.stubGlobal('requestAnimationFrame', (step: () => void) => step())
    page('<p id="note">About it</p>')
    const run = vi.fn()
    hearRoom(run)
    window.dispatchEvent(new MessageEvent('message', { data: { type: 'lab-room', height: null, most: 500, grow: true }, source: window.parent as Window }))
    expect(hidden('note')).toBe(true)
    document.getElementById('wrap')!.insertAdjacentHTML('beforeend', '<p id="late">Later</p>')
    watch()
    expect(hidden('late')).toBe(true)
    window.dispatchEvent(new MessageEvent('message', { data: { type: 'lab-room', height: null, most: 500 }, source: window.parent as Window }))
    expect(hidden('note')).toBe(false)
    vi.unstubAllGlobals()
  })
})

describe('what an experiment says of itself, on a phone', () => {
  it('is still handed to the page, which shows it on a wider screen', () => {
    document.body.innerHTML = `<canvas data-lab-stage></canvas><p>${'What this experiment shows, told at some length. '.repeat(3)}</p>`
    const p = document.querySelector('p')!
    quietText(document, true)
    // jsdom lays nothing out: a browser says that what a rule hides is not to be seen.
    p.checkVisibility = () => !p.matches('[data-lab-quiet]')
    const said: object[] = []
    handOverNotes(document, (m) => said.push(m))
    expect(said).toHaveLength(1)
  })
})
