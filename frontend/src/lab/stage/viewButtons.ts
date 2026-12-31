import type { LabIcon } from '../../types/lab'

// The buttons on the picture of a stage, flat (flat.ts) or deep (stageView.ts). The page's own styles for buttons apply, since they stand in the experiment's page,
// so what matters is set on each.

export const TAP = '44px'
const ICONS: Record<LabIcon, string> = {
  tools: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4',
  close: 'M6 6l12 12M18 6L6 18',
  closer: 'M12 5v14M5 12h14',
  farther: 'M5 12h14',
  pan: 'M12 3v18M3 12h18M9 6l3-3 3 3M9 18l3 3 3-3M6 9l-3 3 3 3M18 9l3 3-3 3',
  reset: 'M4 11l8-7 8 7M6 10v10h12V10',
  free: 'M21 4L3 11l7 3 3 7zM10 14l11-10',
  hold: 'M6 11h12v9H6zM8 11V8a4 4 0 018 0v3',
}
const SVG = 'http://www.w3.org/2000/svg'
const PLAIN = 'box-sizing:border-box;flex:1 1 0;width:auto;min-width:0;height:44px;min-height:0;margin:0;padding:0;border:0;border-radius:4px;font-size:12px;line-height:1;white-space:nowrap;display:flex;align-items:center;justify-content:center'
export const colour = (b: HTMLElement, on: boolean) => {
  b.style.background = on ? 'var(--accent)' : 'transparent'
  b.style.color = on ? 'var(--on-accent)' : 'var(--text)'
}
export const button = (name: string, title: string) => {
  const b = document.createElement('button')
  b.type = 'button'
  b.title = title
  b.style.cssText = PLAIN
  b.textContent = name
  colour(b, false)
  return b
}
export const draw = (b: HTMLElement, icon: LabIcon) => {
  const svg = document.createElementNS(SVG, 'svg')
  for (const [k, v] of Object.entries({ viewBox: '0 0 24 24', width: '20', height: '20', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' })) svg.setAttribute(k, v)
  const path = document.createElementNS(SVG, 'path')
  path.setAttribute('d', ICONS[icon])
  svg.append(path)
  b.replaceChildren(svg)
}
export const iconButton = (icon: LabIcon, name: string, title = name) => {
  const b = button('', title)
  b.setAttribute('aria-label', name)
  draw(b, icon)
  return b
}
/** An icon with its word under it: an icon alone says too little of what it does. `name` is what a reader of the screen is told. */
export const labelled = (icon: LabIcon, name: string, word: string, title = name) => {
  const b = iconButton(icon, name, title)
  const under = document.createElement('span')
  under.textContent = word
  under.setAttribute('aria-hidden', 'true')
  b.append(under)
  Object.assign(b.style, { flexDirection: 'column', gap: '2px', height: '52px', fontSize: '11px' })
  return b
}
export const box = (css: string, className = '') => {
  const e = document.createElement('div')
  e.style.cssText = css
  e.className = className
  return e
}
export const row = (name: string) => {
  const e = box('display:none;align-items:center;gap:2px')
  e.setAttribute('role', 'group')
  e.setAttribute('aria-label', name)
  return e
}
export const show = (e: HTMLElement, on: boolean, as = 'flex') => { e.style.display = on ? as : 'none' }
