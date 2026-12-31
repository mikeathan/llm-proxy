// On a phone and on a wide screen the picture is what is to be seen: the words and figures an experiment writes under it (what a blast reaches, a row of figures,
// how it was made) take its height, and push the player over them. They are hidden in the frame there and handed to the page, which writes them under its player
// (a phone's page does not show them), and shown again where the picture is not grown. Only text goes: what has a control, a graph or a picture stays, and a page
// whose own controls its text may answer (a step to choose) keeps all of it. A page without a stage of the library is left as it is.

const QUIET = 'data-lab-quiet'
/** On a wide screen only a caption and figures are taken, so many characters of them: an article stays in its page, whole and as it was made. */
const WIDE_MOST = 900
/** What stays, and what stays round it. */
const KEPT = 'canvas, button, input, select, textarea, a[href], img, video, svg:not([aria-hidden]), [data-keep], [role="alert"], [aria-live]'
const CONTROLS = 'button, input, select, textarea'

/** The box the library made for a stage, with its tools and labels. */
const isStageBox = (el: Element) => el.querySelector(':scope > canvas') !== null

/** Whether the page has a control of its own, outside the boxes of its pictures. */
const hasControls = (page: Document) => [...page.body.querySelectorAll(CONTROLS)].some((c) => {
  for (let el: Element | null = c; el && el !== page.body; el = el.parentElement) if (isStageBox(el)) return false
  return true
})

/** What lies over the picture takes no room from it. */
const over = (el: Element) => ['absolute', 'fixed'].includes(getComputedStyle(el).position)

function walk(el: Element) {
  for (const child of el.children) {
    if (['SCRIPT', 'STYLE'].includes(child.tagName) || child.matches(KEPT) || isStageBox(child)) continue
    if (child.querySelector('canvas')) walk(child)
    else if (!child.querySelector(KEPT) && !over(child)) child.setAttribute(QUIET, '')
  }
}

const WIDE = 'data-lab-wide'
/** A grown picture takes the frame from side to side: a page that held it to a width of its own left the frame's ground on both sides of it. */
export function widen(page: Document, grown: boolean) {
  for (const el of page.querySelectorAll(`[${WIDE}]`)) el.removeAttribute(WIDE)
  const canvas = page.querySelector('canvas[data-lab-stage]')
  if (!grown || !canvas || page.querySelectorAll('canvas').length > 1) return
  if (!page.getElementById(WIDE)) page.head.append(Object.assign(page.createElement('style'), { id: WIDE, textContent: `[${WIDE}] { max-width: none !important }` }))
  for (let el = canvas.parentElement; el && el !== page.body; el = el.parentElement) el.setAttribute(WIDE, '')
}

/** Gives back whether the picture may grow: not on a wide screen for a page with more than that under it, or with several pictures, whose words stay between them. */
export function quietText(page: Document, grown: boolean, wide = false): boolean {
  for (const el of page.querySelectorAll(`[${QUIET}]`)) el.removeAttribute(QUIET)
  if (!grown) return false
  if (wide && page.querySelectorAll('canvas').length > 1) return false
  if (!page.querySelector('canvas[data-lab-stage]') || hasControls(page)) return true
  // By a rule and not by the element's own style, which the page and the notes it hands over set for themselves.
  if (!page.getElementById(QUIET)) page.head.append(Object.assign(page.createElement('style'), { id: QUIET, textContent: `[${QUIET}] { display: none !important }` }))
  walk(page.body)
  const taken = [...page.querySelectorAll(`[${QUIET}]`)]
  if (!wide || taken.reduce((all, el) => all + (el.textContent?.trim().length ?? 0), 0) <= WIDE_MOST) return true
  for (const el of taken) el.removeAttribute(QUIET)
  return false
}

/** What a block says, its parts apart. Not what the page hid itself, nor what was handed over as a note (notes.ts). */
function wordsOf(node: Node): string {
  if (node.nodeType !== Node.ELEMENT_NODE) return node.textContent?.trim() ?? ''
  const el = node as HTMLElement
  if (el.hidden || el.style.display === 'none') return ''
  return [...el.childNodes].map(wordsOf).filter(Boolean).join(' ')
}

/** A line for each block that was hidden; for a box of several (a row of figures), a line for each of them. */
const linesOf = (block: Element) => {
  const parts = [...block.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent?.trim()) ? [block] : [...block.children]
  return (parts.length ? parts : [block]).map(wordsOf).filter(Boolean)
}

/** Gives back what tells the page the hidden lines, when they are others than last; a page that writes its figures anew is told of by itself. */
export function handOverQuiet(page: Document, say: (message: object) => void) {
  let told = '[]'
  const tell = () => {
    const lines = [...page.querySelectorAll(`[${QUIET}]`)].flatMap(linesOf)
    if (told === (told = JSON.stringify(lines))) return
    say({ type: 'lab-figures', lines })
  }
  new MutationObserver(tell).observe(page.body, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ['style', 'hidden'] })
  return tell
}
