(function () {
  'use strict'
  // The only script this frame's policy lets run by itself: it is pinned by hash, so markup a widget writes cannot start one of its own except through
  // eval here, after the lines below. A peer connection is the one way out no Content-Security-Policy closes (Chromium ignores webrtc 'block'), so it is
  // taken away first. A frame a widget nests gets an origin of its own and this same policy, so it cannot hand the constructor back.
  for (const name of ['RTCPeerConnection', 'webkitRTCPeerConnection', 'mozRTCPeerConnection']) {
    Object.defineProperty(window, name, { value: undefined, writable: false, configurable: false })
  }

  const page = window.parent
  const tell = (message) => page.postMessage(message, '*')
  const problem = (text) => tell({ type: 'widget-error', text: String(text).slice(0, 200) })
  window.addEventListener('error', (e) => problem(e.message || 'the widget failed'))
  window.addEventListener('unhandledrejection', (e) => problem((e.reason && e.reason.message) || e.reason || 'the widget failed'))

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
      (0, eval)(code.join('\n;\n'))
    } catch (e) {
      problem((e && e.message) || e)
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
    if (e.data.type !== 'widget-show' || shown || typeof e.data.code !== 'string') return
    shown = true
    paint(e.data.theme)
    show(e.data.code)
  })
  tell({ type: 'widget-ready' })
})()
