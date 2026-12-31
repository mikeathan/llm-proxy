import { afterEach, describe, expect, it, vi } from 'vitest'
import { handOverQuiet, quietText, widen } from '../../../lab/page/phoneRoom'
import { handOverNotes } from '../../../lab/page/notes'
import { hearRoom } from '../../../lab/page/room'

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

describe('what a grown picture hid', () => {
  it('is handed to the page a line for each figure, anew when it changes, and taken back where the picture is not grown', async () => {
    document.body.innerHTML = '<canvas data-lab-stage></canvas><p id="said">Rough figures.</p><div><div><b>15 kt</b><span>Yield</span></div><div><b>79 m</b><span>Fireball radius</span></div></div><p style="display: none">a note</p>'
    const said: unknown[] = []
    const tell = handOverQuiet(document, (message) => said.push(message))
    quietText(document, true)
    tell()
    expect(said[said.length - 1]).toEqual({ type: 'lab-figures', lines: ['Rough figures.', '15 kt Yield', '79 m Fireball radius'] })
    document.getElementById('said')!.textContent = 'Anew.'
    await new Promise((done) => setTimeout(done))
    expect(said[said.length - 1]).toMatchObject({ lines: ['Anew.', '15 kt Yield', '79 m Fireball radius'] })
    quietText(document, false)
    tell()
    expect(said[said.length - 1]).toEqual({ type: 'lab-figures', lines: [] })
    document.body.innerHTML = ''
  })
})

describe('on a wide screen', () => {
  const stage = '<canvas data-lab-stage></canvas>'
  const quiet = () => document.querySelectorAll('[data-lab-quiet]').length
  it('takes a caption and figures from under one picture', () => {
    document.body.innerHTML = `${stage}<p>15 kilotons.</p><div>79 m</div>`
    expect([quietText(document, true, true), quiet()]).toEqual([true, 2])
    document.body.innerHTML = ''
  })
  it('leaves an article in its page, and does not grow the picture over it; a phone takes it as before', () => {
    document.body.innerHTML = stage + `<p>${'A paragraph of an explanation. '.repeat(6)}</p>`.repeat(7)
    expect([quietText(document, true, true), quiet()]).toEqual([false, 0])
    expect([quietText(document, true), quiet()]).toEqual([true, 7])
    document.body.innerHTML = ''
  })
  it('leaves the words between several pictures where they are', () => {
    document.body.innerHTML = `${stage}<p>Then.</p>${stage}<p>Now.</p>`
    expect([quietText(document, true, true), quiet()]).toEqual([false, 0])
    document.body.innerHTML = ''
  })
})

describe('a picture that is grown', () => {
  const held = '<div class="wrap" style="max-width:700px"><div id="box"><canvas data-lab-stage></canvas></div></div><p style="max-width:72ch">words</p>'
  const widened = () => [...document.querySelectorAll('[data-lab-wide]')].map((e) => e.id || e.className)

  it('is let out of the widths that held it, and held again where it is not grown', () => {
    document.body.innerHTML = held
    widen(document, true)
    expect(widened()).toEqual(['wrap', 'box'])
    widen(document, false)
    expect(widened()).toEqual([])
  })
  it('is left as it is where there are two pictures to share the width', () => {
    document.body.innerHTML = `${held}<canvas></canvas>`
    widen(document, true)
    expect(widened()).toEqual([])
  })
})
