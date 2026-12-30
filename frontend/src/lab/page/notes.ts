import { LAB_NOTE_MAX, LAB_NOTES_MAX } from '../../constants/lab'

// What an experiment writes about itself stands in its frame between the picture and the page's inputs and player, and pushes those out of sight. The frame hands
// that text to the page, which shows it under them. It is taken only where there is a picture to make room for, and only what is plainly a description: a long
// paragraph with no name of its own, in it or on it, so nothing the page reads out its figures into.

const SHORTEST = 90
// What the page will not show in full is not taken from the frame (domain/labMessages.ts cuts at these).

/** What the page keeps hidden is not brought out. What a phone leaves out is (phoneRoom.ts): the page round the frame shows it on a wider screen. */
const seen = (p: Element) => !p.closest('[hidden]') && (!!p.closest('[data-lab-quiet]') || (p.checkVisibility?.() ?? true))

const isNote = (p: Element) => !p.id && seen(p) && !p.querySelector('[id], button, input, select, textarea, canvas, svg, img, a') && !p.closest('button, label') && (p.textContent ?? '').trim().length >= SHORTEST && (p.textContent ?? '').length <= LAB_NOTE_MAX

export function handOverNotes(page: Document, say: (message: object) => void) {
  // An icon is no picture: it is marked as not to be read.
  if (!page.querySelector('canvas, svg:not([aria-hidden])')) return
  const found = [...page.body.querySelectorAll<HTMLElement>('p')].filter(isNote)
  // More than that is an article, which stays whole where it is.
  if (!found.length || found.length > LAB_NOTES_MAX) return
  let told = ''
  const tell = () => {
    const notes = found.map((p) => p.textContent ?? '')
    // A page may write the same words at every frame.
    if (told === (told = JSON.stringify(notes))) return
    say({ type: 'lab-notes', notes })
  }
  for (const p of found) {
    p.style.setProperty('display', 'none', 'important')
    new MutationObserver(tell).observe(p, { childList: true, characterData: true, subtree: true })
  }
  tell()
}
