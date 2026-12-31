// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { handOverNotes } from '../../../lab/page/notes'
import { pictureHeight } from '../../../lab/page/room'
import { pictureMost } from '../../../composables/lab/usePictureMost'
import { parseLabMessage } from '../../../domain/labMessages'

const ABOUT = 'Weather goes from a mild breeze to a thunderstorm with rain and heavy swell. Ships are simplified models.'

describe('the description of an experiment', () => {
  it('goes to the page as text and leaves the frame; a readout and a short line stay', () => {
    document.body.innerHTML = `<canvas></canvas><p id="status">${ABOUT}</p><p class="muted">Press Play.</p><p>Energy of the ball as it falls from the top of the tower to the ground: <span id="e">0</span> joules</p><p class="muted">${ABOUT}</p>`
    const say = vi.fn()
    handOverNotes(document, say)
    expect(say).toHaveBeenCalledWith({ type: 'lab-notes', notes: [ABOUT] })
    const [status, short, readout, about] = [...document.querySelectorAll('p')]
    expect(about!.style.display).toBe('none')
    expect([status, short, readout].map((p) => p!.style.display)).toEqual(['', '', ''])
  })

  it('stays where it is on a page without a picture, whose words are what it shows', () => {
    document.body.innerHTML = `<p>${ABOUT}</p>`
    const say = vi.fn()
    handOverNotes(document, say)
    expect(say).not.toHaveBeenCalled()
  })

  it('leaves what the page keeps hidden where it is', () => {
    document.body.innerHTML = `<canvas></canvas><div hidden><p>${ABOUT}</p></div><p style="display: none">${ABOUT}</p>`
    const say = vi.fn()
    handOverNotes(document, say)
    expect(say).not.toHaveBeenCalled()
  })

  it('is said again when the page rewrites it', async () => {
    document.body.innerHTML = `<canvas></canvas><p>${ABOUT}</p>`
    const say = vi.fn()
    handOverNotes(document, say)
    document.querySelector('p')!.textContent = `${ABOUT} Now it rains.`
    await new Promise((done) => setTimeout(done))
    expect(say).toHaveBeenLastCalledWith({ type: 'lab-notes', notes: [`${ABOUT} Now it rains.`] })
  })

  it('is read by the page as bounded plain words', () => {
    const said = parseLabMessage({ type: 'lab-notes', notes: ['  a   <b>note</b> ', 7, '', 'x'.repeat(5000), 'c', 'd', 'e', 'f', 'g'] })
    expect(said?.type).toBe('notes')
    const { notes } = said as { notes: string[] }
    expect(notes[0]).toBe('a <b>note</b>')
    expect(notes[1]).toHaveLength(1500)
    expect(notes).toHaveLength(6)
  })
})

describe('how high the picture stands in the page', () => {
  it('is no higher than leaves the controls in view, and never less than can be seen', () => {
    expect(pictureHeight(560, null, 30, 330)).toBe(330)
    expect(pictureHeight(300, null, 30, 330)).toBe(300)
    expect(pictureHeight(560, null, 30, 90)).toBe(240)
    expect(pictureHeight(560, null, 30)).toBe(560)
    expect(pictureHeight(560, 800, 100, 330)).toBe(700)
  })
})

describe('a description the page writes again', () => {
  it('is told to the page only when its words change', async () => {
    const words = 'Weather: from a mild breeze to a thunderstorm with rain, lightning and a heavy swell on the open sea. '
    document.body.innerHTML = `<canvas></canvas><p>${words}</p>`
    const said: object[] = []
    handOverNotes(document, (m) => said.push(m))
    const p = document.querySelector('p')!
    p.textContent = words
    await new Promise((done) => setTimeout(done, 0))
    expect(said).toHaveLength(1)
    p.textContent = `${words}Now at dusk.`
    await new Promise((done) => setTimeout(done, 0))
    expect(said).toHaveLength(2)
  })
})

describe('words the page would not show in full', () => {
  const long = 'Weather: from a mild breeze to a thunderstorm with rain, lightning and a heavy swell on the open sea. '
  const handed = (body: string) => {
    document.body.innerHTML = `<canvas></canvas>${body}`
    const said: object[] = []
    handOverNotes(document, (m) => said.push(m))
    return { said, hidden: [...document.querySelectorAll('p')].filter((p) => p.style.display === 'none').length }
  }
  it('stay where they are: all of an article, and a paragraph too long to be told', () => {
    expect(handed(`<p>${long}</p>`.repeat(7))).toEqual({ said: [], hidden: 0 })
    expect(handed(`<p>${long.repeat(20)}</p><p>${long}</p>`).hidden).toBe(1)
  })
})

describe('a tall set of inputs', () => {
  it('does not take the picture away', () => {
    expect(pictureMost(660, 156, 40)).toBe(334)
    expect(pictureMost(800, 620, 52)).toBe(360)
    expect(pictureMost(800, 0, 52)).toBeUndefined()
  })
  it('is not there to give up where the picture is to fill the window', () => {
    expect(pictureMost(900, 0, 52, true)).toBe(718)
  })
})
