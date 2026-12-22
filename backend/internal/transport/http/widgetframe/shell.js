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
  function problem(text, error) {
    const said = { type: 'widget-error', text: String(text).slice(0, 200), name: '', line: 0 }
    try {
      if (error && typeof error === 'object') {
        said.name = String(error.name).slice(0, 40)
        said.line = Number((AT.exec(String(error.stack)) || [])[1]) || 0
      }
    } catch {
      // an error that cannot be read is told without its place
    }
    tell(said)
  }
  window.addEventListener('error', (e) => problem(e.message || 'the widget failed', e.error))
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

  function show(html) {
    document.body.innerHTML = html
    const code = []
    for (const s of document.body.querySelectorAll('script')) {
      if (!s.type || /javascript|module/i.test(s.type)) code.push(s.textContent)
    }
    window.addEventListener('click', submitByHand)
    window.addEventListener('click', holdLinks)
    new ResizeObserver(measure).observe(document.body)
    try {
      (0, eval)(code.join('\n;\n') + '\n//# sourceURL=' + SOURCE)
    } catch (e) {
      problem((e && e.message) || e, e)
    }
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
    show(e.data.code)
  })
  tell({ type: 'widget-ready' })
})()
