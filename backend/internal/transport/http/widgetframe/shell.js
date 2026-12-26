(function () {
  'use strict'
  // The only script this frame's policy lets run by itself: it is pinned by hash, so markup a widget writes cannot start one of its own except through
  // eval here, after the lines below. A peer connection is the one way out no Content-Security-Policy closes (Chromium ignores webrtc 'block'), so it is
  // taken away first. A frame a widget nests gets an origin of its own and this same policy, so it cannot hand the constructor back.
  for (const name of ['RTCPeerConnection', 'webkitRTCPeerConnection', 'mozRTCPeerConnection', 'XSLTProcessor']) {
    Object.defineProperty(window, name, { value: undefined, writable: false, configurable: false })
  }

  // A widget holds no page of its own: what is pressed in a nested page is out of reach of the listeners below. The policy lets no address into a frame, so
  // the only way to fill one is text, and every string that becomes markup passes here first (Trusted Types; the policy names this one and no other). XSLT,
  // which builds elements without a string, was taken away above.
  const NESTED = /<(\/?)([^\s<>\/:]*:)?(?=(?:iframe|frame|frameset|fencedframe|object|embed)\b)/gi
  if (window.trustedTypes) {
    window.trustedTypes.createPolicy('default', {
      createHTML: (html, _type, sink) => (/srcdoc/i.test(sink || '') ? '' : html.replace(/<!ENTITY/gi, '<!--').replace(NESTED, '<$1$2x-')),
      createScript: (code) => code,
    })
  }

  // The widget runs in this same page, so whatever the guards here look up later it could have replaced: what they use is taken now, and called through
  // apply. The filter above calls string and pattern methods, which look up others in turn, so those two are frozen. Opening the document again would take
  // every listener off the window, so that is gone too.
  const apply = Reflect.apply
  const getter = (of, name) => Object.getOwnPropertyDescriptor(of.prototype, name).get
  const prevent = Event.prototype.preventDefault
  const closest = Element.prototype.closest
  const target = getter(Event, 'target')
  const ctrl = getter(MouseEvent, 'ctrlKey')
  const meta = getter(MouseEvent, 'metaKey')
  const shift = getter(MouseEvent, 'shiftKey')
  const alt = getter(MouseEvent, 'altKey')
  Object.freeze(String.prototype)
  Object.freeze(RegExp.prototype)
  for (const name of ['open', 'write', 'writeln']) {
    Object.defineProperty(Document.prototype, name, { value: undefined, writable: false, configurable: false })
  }

  // A middle press opens a link in a tab of its own, sandbox or not, and so does the browser's menu for one, or a link dragged out of the frame: a tab whose
  // address a widget wrote, which may hold a reading. None does anything here. These run first (on the window, before the widget has a script) and ask about
  // the press and not about the link, which a widget can keep out of sight in a closed shadow tree. The menu stays on a field, for pasting.
  const refuse = (e) => { apply(prevent, e, []) }
  window.addEventListener('auxclick', refuse, true)
  window.addEventListener('dragstart', refuse, true)
  window.addEventListener('click', (e) => {
    if (apply(ctrl, e, []) || apply(meta, e, []) || apply(shift, e, []) || apply(alt, e, [])) refuse(e)
  }, true)
  window.addEventListener('contextmenu', (e) => {
    let field = null
    try {
      field = apply(closest, apply(target, e, []), ['input, textarea'])
      if (field && apply(closest, field, ['a, area'])) field = null
    } catch {
      field = null
    }
    if (!field) refuse(e)
  }, true)

  const page = window.parent
  const tell = (message) => page.postMessage(message, '*')
  // The widget's code is run under this name, so that the place it failed at can be read from the error: the page may ask for it to be fixed there.
  const SOURCE = 'widget-code'
  const AT = /widget-code:(\d+)/
  // Code that cannot be read never ran, so its error's stack holds no line of it; `at` is the line the browser gives with its report of the error.
  function problem(text, error, at) {
    const said = { type: 'widget-error', text: String(text).slice(0, 200), name: '', line: 0 }
    try {
      if (error && typeof error === 'object') {
        said.name = String(error.name).slice(0, 40)
        said.line = Number((AT.exec(String(error.stack)) || [])[1]) || (said.name === 'SyntaxError' && Number(at)) || 0
      }
    } catch {
      // an error that cannot be read is told without its place
    }
    tell(said)
  }
  window.addEventListener('error', (e) => problem((e.error && e.error.message) || e.message || 'the widget failed', e.error, e.lineno))
  window.addEventListener('unhandledrejection', (e) => problem((e.reason && e.reason.message) || e.reason || 'the widget failed', e.reason))

  const COLOURS = ['bg', 'panel', 'text', 'muted', 'line', 'accent', 'on-accent', 'good', 'bad']
  function paint(theme) {
    if (!theme || typeof theme !== 'object') return
    for (const name of COLOURS) if (typeof theme[name] === 'string') document.documentElement.style.setProperty('--' + name, theme[name])
    document.documentElement.style.colorScheme = theme.scheme === 'light' ? 'light' : 'dark'
  }

  // The page makes the frame as tall as it is told. A widget with no height of its own (all of it fixed to the frame) is given one, and one that takes its
  // height from the frame is not followed when it grows by what the frame grew, or the two would push each other to the limit.
  const FILL = 320
  const PADDING = 4 // the body's own, in shell.css
  let sent = 0
  let inner = 0
  function measure() {
    const own = Math.ceil(document.body.getBoundingClientRect().height)
    const height = own > PADDING ? own : FILL
    const grewWithFrame = sent > 0 && window.innerHeight !== inner && height - sent === window.innerHeight - inner
    inner = window.innerHeight
    if (height !== sent && !grewWithFrame) tell({ type: 'widget-height', height: (sent = height) })
  }

  // What a model cannot see of its own drawing, measured on the card a widget is tried on: words cut off at the side, words over other words or over the edge
  // of a box or with a line through them, words too small to read, words in nearly the colour behind them, words broken into a column of letters, and a
  // drawing that is a speck in the corner of its canvas. Only these six names are ever told, never a word of the widget's or where
  // it stands: one with readings could put a value in them. What cannot be told for certain (a picture or a gradient behind the words) is no fault.
  const LOOK_AFTER = 700
  const MOST_WORDS = 400
  const SMALLEST = 8 // px on the screen
  const FAINTEST = 3 // the contrast large words need
  const SLACK = 2
  const SHAPES = 'rect, circle, ellipse, polygon, path'
  const isSvg = (el) => el instanceof SVGElement

  /** Every line of words that is shown: its element, its box on the screen and the size of its letters there. */
  function shownWords() {
    const found = []
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
    while (walk.nextNode() && found.length < MOST_WORDS) {
      const node = walk.currentNode
      const el = node.parentElement
      if (!node.data.trim() || !el || el.closest('script, style, option, title, desc, defs')) continue
      if (el.checkVisibility && !el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue
      const range = document.createRange()
      range.selectNodeContents(node)
      const m = isSvg(el) && el.getScreenCTM ? el.getScreenCTM() : null
      const size = parseFloat(getComputedStyle(el).fontSize) * (m ? Math.hypot(m.a, m.b) : 1)
      for (const box of isSvg(el) ? [el.getBoundingClientRect()] : range.getClientRects()) if (box.width > 1 && box.height > 1) found.push({ el, box, size })
    }
    return found
  }

  /** Words in something that scrolls or cuts on purpose are meant to run on. */
  function runsOn(el) {
    for (let at = el; at && at !== document.body; at = at.parentElement) if (!isSvg(at) && getComputedStyle(at).overflowX !== 'visible') return true
    return false
  }

  const holds = (box, words) => words.left >= box.left - SLACK && words.right <= box.right + SLACK && words.top >= box.top - SLACK && words.bottom <= box.bottom + SLACK
  function shared(a, b) {
    return { left: Math.max(a.left, b.left), right: Math.min(a.right, b.right), top: Math.max(a.top, b.top), bottom: Math.min(a.bottom, b.bottom) }
  }
  /** A line's box is taller than its letters. */
  const letters = (box) => ({ left: box.left, right: box.right, top: box.top + box.height * 0.2, bottom: box.bottom - box.height * 0.2 })

  function rgba(text) {
    const m = /^rgba?\(([\d.]+),? ([\d.]+),? ([\d.]+)(?:(?:,| \/) ([\d.]+))?\)$/.exec(text)
    return m && [Number(m[1]), Number(m[2]), Number(m[3]), m[4] === undefined ? 1 : Number(m[4])]
  }
  /** What an element paints under the words on it: a colour, null for nothing, undefined when that cannot be told. */
  function paints(el) {
    const style = getComputedStyle(el)
    if (el.matches('canvas, img, video, image') || Number(style.opacity) < 1) return undefined
    const shape = isSvg(el) && el.matches(SHAPES)
    if (isSvg(el) && !shape && el.localName !== 'svg') return null
    if (shape ? style.fill === 'none' : style.backgroundImage === 'none' && /^rgba\(0, 0, 0, 0\)$/.test(style.backgroundColor)) return null
    if (shape ? Number(style.fillOpacity) < 1 : style.backgroundImage !== 'none') return undefined
    const colour = rgba(shape ? style.fill : style.backgroundColor)
    return colour && colour[3] === 1 ? colour : undefined
  }
  function light(colour) {
    const [r, g, b] = colour.slice(0, 3).map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4))
    return 0.2126 * r + 0.7152 * g + 0.0722 * b
  }
  function isFaint({ el, box }) {
    const pile = document.elementsFromPoint((box.left + box.right) / 2, (box.top + box.bottom) / 2)
    const at = pile.indexOf(el)
    const ink = rgba(isSvg(el) ? getComputedStyle(el).fill : getComputedStyle(el).color)
    if (at < 0 || !ink || !ink[3]) return false // words wholly see-through are hidden on purpose
    for (const under of pile.slice(at)) {
      const behind = paints(under)
      if (behind === undefined) return false
      if (!behind) continue
      const [a, b] = [light(ink.slice(0, 3).map((v, i) => v * ink[3] + behind[i] * (1 - ink[3]))), light(behind)]
      return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05) < FAINTEST
    }
    return false
  }

  /** Whether both are seen where they meet: neither is behind something painted, such as a window opened over the rest. */
  function bothSeen(a, b, meet) {
    const pile = document.elementsFromPoint((meet.left + meet.right) / 2, (meet.top + meet.bottom) / 2)
    const [first, last] = [pile.indexOf(a), pile.indexOf(b)].sort((x, y) => x - y)
    return first >= 0 && pile.slice(first, last).every((el) => paints(el) === null)
  }
  function overWords(words) {
    return words.some((a, i) => words.slice(i + 1).some((b) => {
      if (a.el.contains(b.el) || b.el.contains(a.el)) return false
      const meet = shared(letters(a.box), letters(b.box))
      return meet.right - meet.left > SLACK && meet.bottom - meet.top > SLACK && bothSeen(a.el, b.el, meet)
    }))
  }
  /** Words of a drawing half on and half off a box that has words of its own. A bar with its value across the end is no such box. */
  function overEdge(words) {
    const drawn = words.filter((w) => isSvg(w.el))
    const boxes = [...document.body.querySelectorAll('svg rect')].map((el) => el.getBoundingClientRect())
    return boxes.some((box) => drawn.some((w) => holds(box, w.box)) && drawn.some((w) => {
      const meet = shared(box, letters(w.box))
      return !holds(box, w.box) && !holds(w.box, box) && meet.right - meet.left > SLACK * 2 && meet.bottom - meet.top > SLACK
    }))
  }

  /** Words of the page that stick out below the box they are in, which was given a height too small for them. What is placed by hand, as a badge is, is meant. */
  function overBox(words) {
    return words.some(({ el, box }) => {
      if (isSvg(el)) return false
      for (let at = el; at && at !== document.body; at = at.parentElement) {
        const style = getComputedStyle(at)
        if (/absolute|fixed/.test(style.position) || style.overflowY !== 'visible') return false
        if (style.display !== 'inline' && parseFloat(style.borderBottomWidth) > 0 && !/^rgba\(.*, 0\)$/.test(style.borderBottomColor)) {
          return letters(box).bottom > at.getBoundingClientRect().bottom + SLACK
        }
      }
      return false
    })
  }

  /** Words in so narrow a column that they are broken inside: more lines than words. A long name over two lines is none. */
  function isSqueezed(words) {
    const texts = new Map()
    for (const w of words) if (!isSvg(w.el)) texts.set(w.el, [...(texts.get(w.el) || []), w])
    return [...texts].some(([el, lines]) => lines.length > 2 && lines.length > el.textContent.trim().split(/\s+/).length && lines.every((w) => w.box.width < w.size * 4))
  }

  const STEPS = 60
  /** A drawn line that runs through words of the page, or between two lines of one text: an arrow laid over the boxes it joins. */
  function struckThrough(words) {
    const lines = [...document.body.querySelectorAll('line, polyline, path')].filter((el) => !el.closest('defs, marker') && getComputedStyle(el).stroke !== 'none' && el.getTotalLength && el.getScreenCTM()).slice(0, 40)
    const texts = new Map()
    for (const { el, box } of words) {
      const all = texts.get(el) || box
      if (!isSvg(el)) texts.set(el, { left: Math.min(all.left, box.left), right: Math.max(all.right, box.right), top: Math.min(all.top, box.top), bottom: Math.max(all.bottom, box.bottom) })
    }
    const crossed = [...texts].map(([el, box]) => [el, { ...box, top: box.top + SLACK * 2, bottom: box.bottom - SLACK * 2 }])
    return lines.some((line) => {
      const [length, m] = [line.getTotalLength(), line.getScreenCTM()]
      const points = Array.from({ length: STEPS + 1 }, (_, i) => line.getPointAtLength((length * i) / STEPS).matrixTransform(m))
      const own = line.getAttribute('style')
      line.style.pointerEvents = 'stroke' // a drawing that lets presses through is not found at a point; put back at once
      const struck = crossed.some(([el, box]) => points.filter((p) => p.x > box.left && p.x < box.right && p.y > box.top && p.y < box.bottom &&
        bothSeen(el, line, { left: p.x, right: p.x, top: p.y, bottom: p.y })).length > 1)
      if (own === null) line.removeAttribute('style')
      else line.setAttribute('style', own)
      return struck
    })
  }

  const SPECK = 12 // px
  /** Whether all that a canvas shows is in its first few pixels: a shape of size 1 that was never made larger. It is copied, since asking for its context could spoil it. */
  function isSpeck(canvas) {
    const { width, height } = canvas
    if (width < 80 || height < 80 || width * height > 2e6) return false
    const copy = Object.assign(document.createElement('canvas'), { width, height }).getContext('2d')
    copy.drawImage(canvas, 0, 0)
    const seen = new Uint32Array(copy.getImageData(0, 0, width, height).data.buffer)
    const ground = seen[Math.floor(height / 2) * width + Math.floor(width / 2)]
    let marks = 0
    for (let i = 0; i < seen.length; i++) {
      if (seen[i] === ground) continue
      if (i % width > SPECK || i / width > SPECK) return false
      marks++
    }
    return marks > 0
  }

  function look() {
    const wide = document.documentElement.clientWidth
    if (document.hidden || wide < 100) return []
    const words = shownWords()
    // Words wholly past the left side are put there on purpose, for a screen reader; past the right side they make the card scroll sideways.
    const cut = ({ el, box }) => (box.right > wide + SLACK || (box.left < -SLACK && box.right > 0)) && !runsOn(el)
    const faults = { cut: words.some(cut), overlap: overWords(words) || overEdge(words) || overBox(words) || struckThrough(words), tiny: words.some((w) => w.size < SMALLEST), faint: words.some(isFaint),
      narrow: isSqueezed(words), speck: [...document.querySelectorAll('canvas')].some(isSpeck) }
    return Object.keys(faults).filter((name) => faults[name])
  }

  // Looked at once it has settled, twice, so that something passing by is no fault; again when it was used, given readings or made another width.
  const faults = new Set()
  let looking = 0
  function lookSoon() {
    clearTimeout(looking)
    looking = setTimeout(() => {
      const first = tryLook()
      if (first.length) looking = setTimeout(() => {
        const before = faults.size
        for (const name of tryLook()) if (first.includes(name)) faults.add(name)
        if (faults.size > before) tell({ type: 'widget-look', faults: [...faults] })
      }, LOOK_AFTER)
    }, LOOK_AFTER)
  }
  function tryLook() {
    try {
      return look()
    } catch {
      return [] // a widget may have replaced what is used here
    }
  }
  function keepLooking() {
    let width = window.innerWidth
    window.addEventListener('resize', () => { if (window.innerWidth !== width) { width = window.innerWidth; lookSoon() } })
    for (const used of ['click', 'input', 'change', 'readings']) window.addEventListener(used, lookSoon)
    lookSoon()
  }

  // A sandboxed frame without allow-forms drops a submit before its handlers hear of it, so a form's own button is turned into the event they wait for.
  function submitByHand(e) {
    const button = e.target instanceof Element && e.target.closest('button, input[type="submit"], input[type="image"]')
    if (!button || !button.form || button.type !== 'submit' || e.defaultPrevented) return
    e.preventDefault()
    if (!button.form.noValidate && !button.form.reportValidity()) return
    button.form.dispatchEvent(new SubmitEvent('submit', { bubbles: true, cancelable: true, submitter: button }))
  }

  // A link would take the frame off this page, which ends the widget; one to a place in the page still works.
  function holdLinks(e) {
    const link = e.target instanceof Element && e.target.closest('a[href], area[href]')
    if (link && !(link.getAttribute('href') || '').startsWith('#')) e.preventDefault()
  }

  // What a widget with no readings may keep between visits (ADR-0161): the page gives back the last text it was sent, and is sent a new one at each save. The
  // page decides whether it keeps any. An older version of the widget may have written what comes back, so one that cannot be read is nothing.
  const MEMORY_MAX = 4096
  function remember(text) {
    let value = null
    try {
      if (typeof text === 'string') value = JSON.parse(text)
    } catch {
      value = null
    }
    const save = (next) => {
      const said = JSON.stringify(next)
      if (typeof said !== 'string' || said.length > MEMORY_MAX) return false
      tell({ type: 'widget-memory', text: said })
      return true
    }
    Object.defineProperty(window, 'widgetMemory', { value: Object.freeze({ value, save }), writable: true, configurable: true })
  }

  function show(html, library, city) {
    document.body.innerHTML = html
    const code = []
    for (const s of document.body.querySelectorAll('script')) {
      if (!s.type || /javascript|module/i.test(s.type)) code.push(s.textContent)
    }
    window.addEventListener('click', submitByHand)
    window.addEventListener('click', holdLinks)
    new ResizeObserver(measure).observe(document.body)
    // Run from a listener and not caught: what it throws goes to the error listener above, which alone is told the line of code that cannot be read, and the
    // lines below still run.
    const runner = new EventTarget()
    // An experiment of the Lab has the page's own library first (ADR-0188), under another name so that no line of it is taken for the experiment's.
    // The map of the place it names is numbers, there for that library to read and never run (ADR-0192).
    if (typeof library === 'string' && city && typeof city === 'object') Object.defineProperty(window, 'labCity', { value: city })
    if (typeof library === 'string') runner.addEventListener('run', () => { (0, eval)(library + '\n//# sourceURL=frame-library') })
    runner.addEventListener('run', () => { (0, eval)(code.join('\n;\n') + '\n//# sourceURL=' + SOURCE) })
    runner.dispatchEvent(new Event('run'))
    // The page was loaded long before the widget came, so a script that waits for it hears it now.
    document.dispatchEvent(new Event('DOMContentLoaded', { bubbles: true }))
    window.dispatchEvent(new Event('load'))
    measure()
  }

  let shown = false
  window.addEventListener('message', (e) => {
    if (e.source !== page || !e.data) return
    if (e.data.type === 'widget-theme') return paint(e.data.theme)
    // The readings this widget was saved with (ADR-0160), pushed by the page after the code; there is nothing here that asks for one.
    if (e.data.type === 'widget-readings' && shown) return void window.dispatchEvent(new CustomEvent('readings', { detail: e.data.readings }))
    if (e.data.type !== 'widget-show' || shown || typeof e.data.code !== 'string') return
    shown = true
    paint(e.data.theme)
    remember(e.data.memory)
    show(e.data.code, e.data.library, e.data.city)
    if (e.data.look === true) keepLooking()
  })
  // The frame's own process hears how large it is a moment after it has loaded, and a drawing is often measured once, as it starts: the code is asked for only
  // when there is a size. A frame that is given none, because it is not on the screen, asks after a while all the same.
  const SIZE_WAIT = 500
  let asked = false
  function ask() {
    if (asked) return
    asked = true
    window.removeEventListener('resize', ask)
    tell({ type: 'widget-ready' })
  }
  if (window.innerWidth > 0) ask()
  else {
    window.addEventListener('resize', ask)
    setTimeout(ask, SIZE_WAIT)
  }
})()
