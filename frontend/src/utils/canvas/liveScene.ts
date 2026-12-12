import { Color, PerspectiveCamera, WebGLRenderer, Vector3, type Scene as ThreeScene } from 'three'
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import { SCENE_AUTO_SPIN, SCENE_FIT_MAX, SCENE_FRAME_ASPECT, SCENE_LIVE_MAX, SCENE_TOP_TILT, SCENE_VIEW, SCENE_ZOOM_MAX, SCENE_ZOOM_MIN } from '../../constants/canvas'
import type { ContextOwner, LiveScene, Scene, SceneEffects, SceneRig } from '../../types/canvas'
import { ContextPool } from './liveContexts'
import { effectsOf, makeRig } from './sceneEffects'
import { attachEnvironment, configureRenderer, releaseEnvironment } from './sceneLook'
import { buildWorld, DEG, placeCamera } from './sceneWorld'

// A scene drawn live: dragged to orbit (mouse, touch and pen through OrbitControls) and, unless the person asked for reduced motion,
// turning slowly until touched. The WebGL context is lent by the pool (liveContexts) and the view draws only while on screen, so a page of
// scenes holds a few contexts and an idle one costs no frames. The still picture (sceneRender) shows whenever a view is not live.

/** The longest time one frame may advance the scene, in seconds, so a slow frame or a resumed tab does not jump. */
const MAX_STEP = 0.1

const pool = new ContextPool(() => {
  const gl = new WebGLRenderer({ antialias: true, alpha: true })
  configureRenderer(gl)
  return gl
}, SCENE_LIVE_MAX)

/** Calls `retry` once a context may be free; answers how to stop waiting. */
export const waitForSlot = (retry: () => void) => pool.wait(retry)

/**
 * Starts a live view inside `host`, or answers null when no context could be had. `onEnd` is called once when the view ends for any
 * reason (the owner, the pool taking its context, a lost context), so the owner can show the still again.
 */
export function startLive(host: HTMLElement, scene: Scene, motion: boolean, onEnd: () => void, onHint: () => void = () => {}): LiveScene | null {
  let ended = false
  let onScreen = true
  let leftAt: number | null = null
  let running = false
  let world: ThreeScene | null = null
  let disposeWorld = () => {}
  // Solids that move (spin, orbit): time runs only while the loop does, so a view that left the screen resumes where it stopped.
  let pose: (t: number) => void = () => {}
  let animated = false
  let t = 0
  let last = 0
  let controls: OrbitControls | null = null
  // The framed view: its distance at the scene's own aspect, the direction and centre a reset returns to, how much a narrow view pulls back, and whether the scene may turn by itself.
  let framed = 1
  let fit = 1
  let spins = false
  let expanded = false
  const homeDirection = new Vector3(0, 0, 1)
  const homeCentre = new Vector3()
  // Bloom and occlusion run only while expanded (ADR-0129): the rig is made when the view is expanded (or once it has a size), remade for a new scene, resized with the view, and freed on collapse or end.
  let effects: SceneEffects = { bloom: false, occlusion: false }
  let rig: SceneRig | null = null
  let watcher: ResizeObserver | null = null
  const owner: ContextOwner = { seenAt: () => leftAt, evict: () => end() }
  const gl = pool.acquire(owner)
  if (!gl) return null
  const canvas = gl.domElement
  const camera = new PerspectiveCamera(SCENE_VIEW.fov, SCENE_VIEW.width / SCENE_VIEW.height)

  const stopLoop = () => { running = false; gl.setAnimationLoop(null) }
  const dropRig = () => { rig?.dispose(); rig = null }
  // Made once per scene and expansion; a resize only resizes it (a dialog animating open fires many).
  const refreshRig = () => {
    dropRig()
    const w = host.clientWidth
    const h = host.clientHeight
    if (expanded && world && w && h) rig = makeRig(gl, world, camera, effects, w, h)
  }
  const draw = () => { if (!world) return; if (rig) rig.render(); else gl.render(world, camera) }
  // Draws only when something moves: spinning and damping keep the loop going; a still view, or a reduced-motion drag, draws once per change.
  // The 'change' listener never draws or updates itself: update() fires 'change' before it records the new position, so that would recurse.
  const frame = () => {
    const now = performance.now()
    const step = Math.min((now - last) / 1000, MAX_STEP)
    if (animated) {
      t += step
      pose(t)
    }
    last = now
    // The step in seconds makes the auto-turn the same speed on any display; an update with no step (a snapshot, a turn) adds none.
    const moved = controls?.update(step) ?? false
    draw()
    if (!moved && !controls?.autoRotate && !animated) stopLoop()
  }
  const requestFrame = () => {
    if (ended || !onScreen || running) return
    running = true
    last = performance.now()
    gl.setAnimationLoop(frame)
  }
  const resize = () => {
    const w = host.clientWidth
    const h = host.clientHeight
    if (!w || !h) return
    gl.setSize(w, h, false)
    camera.aspect = w / h
    camera.updateProjectionMatrix()
    refit(Math.min(Math.max(SCENE_FRAME_ASPECT / camera.aspect, 1), SCENE_FIT_MAX))
    if (rig) rig.resize(w, h)
    else if (expanded) refreshRig()
    draw()
  }
  const onLost = () => end(true)
  // The zoom limits follow the framed distance and the pull-back of a narrow view.
  const setLimits = () => {
    if (!controls) return
    controls.minDistance = framed * fit * SCENE_ZOOM_MIN
    controls.maxDistance = framed * fit * SCENE_ZOOM_MAX
  }
  // A narrower view is farther away by the ratio of the change, so what the person zoomed to stays in proportion.
  function refit(next: number) {
    if (next === fit) return
    if (controls) {
      const offset = camera.position.clone().sub(controls.target).multiplyScalar(next / fit)
      camera.position.copy(controls.target).add(offset)
    }
    fit = next
    setLimits()
  }
  // A wheel over an inline view belongs to the page unless Ctrl or ⌘ is held (a trackpad pinch arrives as Ctrl + wheel); the expanded view takes every wheel.
  const onWheel = (e: WheelEvent) => {
    if (expanded || e.ctrlKey || e.metaKey) return
    e.stopPropagation()
    onHint()
  }

  function show(next: Scene, keepView = false) {
    // A changed source keeps the view the person turned to: only the framing (centre and distance) follows the new scene.
    const direction = keepView && controls ? camera.position.clone().sub(controls.target).normalize() : null
    disposeWorld()
    const built = buildWorld(next)
    world = built.world
    effects = effectsOf(next, false)
    attachEnvironment(world, gl!)
    disposeWorld = built.dispose
    pose = built.pose
    t = 0
    // Under reduced motion nothing moves, the scene still turns under the hand. A scene with motion of its own does not also turn on its own: two motions are hard to follow.
    animated = motion && built.moving
    if (controls) controls.autoRotate = motion && !built.moving && (!keepView || controls.autoRotate)
    spins = motion && !built.moving
    const { centre } = placeCamera(camera, world, next.camera, 0)
    framed = camera.position.distanceTo(centre)
    homeCentre.copy(centre)
    homeDirection.copy(camera.position).sub(centre).normalize()
    if (direction) {
      camera.position.copy(centre).addScaledVector(direction, camera.position.distanceTo(centre))
      camera.lookAt(centre)
    }
    camera.position.sub(centre).multiplyScalar(fit).add(centre)
    controls?.target.copy(centre)
    setLimits()
    controls?.update(0)
    gl!.setClearColor(next.background ? new Color(next.background) : 0x000000, next.background ? 1 : 0)
    refreshRig()
    draw()
  }

  function end(lost = false) {
    if (ended) return
    ended = true
    stopLoop()
    dropRig()
    controls?.removeEventListener('change', requestFrame)
    controls?.dispose()
    watcher?.disconnect()
    host.removeEventListener('wheel', onWheel, { capture: true })
    canvas.removeEventListener('webglcontextlost', onLost)
    disposeWorld()
    canvas.remove()
    if (lost) {
      // A lost renderer is not lent again: free what it holds before the pool makes a new one.
      releaseEnvironment(gl!)
      gl!.dispose()
      pool.drop(gl!)
    } else pool.release(gl!)
    onEnd()
  }

  try {
    gl.setPixelRatio(Math.min(globalThis.devicePixelRatio || 1, 2))
    Object.assign(canvas.style, { position: 'absolute', inset: '0', width: '100%', height: '100%', display: 'block' })
    host.appendChild(canvas)
    canvas.addEventListener('webglcontextlost', onLost)
    controls = new OrbitControls(camera, canvas)
    // Inline, a vertical swipe scrolls the chat and a sideways one orbits; a plain wheel scrolls the page and Ctrl/⌘ + wheel zooms (the way embedded maps do),
    // so the page is never trapped. Expanded, the view owns every gesture (setExpanded). A picture that frames itself needs no pan.
    host.addEventListener('wheel', onWheel, { capture: true })
    canvas.style.touchAction = 'pan-y'
    controls.enableZoom = true
    controls.enablePan = false
    controls.enableDamping = motion
    controls.autoRotate = motion
    controls.autoRotateSpeed = SCENE_AUTO_SPIN
    controls.addEventListener('change', requestFrame)
    // Turning stops at the first touch.
    controls.addEventListener('start', () => { if (controls) controls.autoRotate = false })
    show(scene)
    watcher = new ResizeObserver(resize)
    watcher.observe(host)
    resize()
    requestFrame()
  } catch {
    end()
    return null
  }

  return {
    zoom(factor) {
      if (ended || !controls || !(factor > 0)) return
      const offset = camera.position.clone().sub(controls.target).multiplyScalar(1 / factor)
      camera.position.copy(controls.target).add(offset)
      controls.autoRotate = false
      controls.update(0)
      requestFrame()
    },
    reset() {
      if (ended || !controls) return
      controls.target.copy(homeCentre)
      camera.position.copy(homeCentre).addScaledVector(homeDirection, framed * fit)
      camera.lookAt(homeCentre)
      controls.autoRotate = spins
      controls.update(0)
      requestFrame()
    },
    top() {
      if (ended || !controls) return
      controls.target.copy(homeCentre)
      camera.position.copy(homeCentre).addScaledVector(new Vector3(0, 1, SCENE_TOP_TILT).normalize(), framed * fit)
      camera.lookAt(homeCentre)
      controls.autoRotate = false
      controls.update(0)
      requestFrame()
    },
    setExpanded(on) {
      if (ended || on === expanded) return
      expanded = on
      canvas.style.touchAction = on ? 'none' : 'pan-y'
      refreshRig()
      requestFrame()
    },
    turn(degrees) {
      if (ended || !controls) return
      const offset = new Vector3().subVectors(camera.position, controls.target).applyAxisAngle(camera.up, degrees * DEG)
      camera.position.copy(controls.target).add(offset)
      controls.autoRotate = false
      controls.update(0)
      requestFrame()
    },
    snapshot() {
      controls?.update(0)
      draw()
      return canvas.toDataURL('image/png')
    },
    setScene(next) {
      if (ended) return
      show(next, true)
      requestFrame()
    },
    setOnScreen(on) {
      if (ended || on === onScreen) return
      onScreen = on
      if (on) { leftAt = null; requestFrame() } else { leftAt = performance.now(); stopLoop() }
    },
    end: () => end(),
  }
}
