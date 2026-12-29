// On a phone the picture is what is to be seen: the words and figures an experiment writes under it (what a blast reaches, a row of figures, how it was made)
// halve it, so they are hidden there, and shown again on a wider screen. Only text goes: what has a control, a graph or a picture stays, and a page whose own
// controls its text may answer (a step to choose) keeps all of it. A page without a stage of the library is left as it is.

const QUIET = 'data-lab-quiet'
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

export function quietText(page: Document, phone: boolean) {
  for (const el of page.querySelectorAll(`[${QUIET}]`)) el.removeAttribute(QUIET)
  if (!phone || !page.querySelector('canvas[data-lab-stage]') || hasControls(page)) return
  // By a rule and not by the element's own style, which the page and the notes it hands over set for themselves.
  if (!page.getElementById(QUIET)) page.head.append(Object.assign(page.createElement('style'), { id: QUIET, textContent: `[${QUIET}] { display: none !important }` }))
  walk(page.body)
}
